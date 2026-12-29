// Package server is the HTTP API and the embedded web UI.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jmoiron/sqlx"

	"github.com/jdbnet/reframe/internal/auth"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/events"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/logbuf"
	"github.com/jdbnet/reframe/internal/preview"
	"github.com/jdbnet/reframe/internal/queue"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
	"github.com/jdbnet/reframe/internal/watcher"
)

// Places are the folders the server makes for itself.
type Places struct {
	Uploads string `json:"uploads"` // empty on the desktop
	Output  string `json:"output"`  // suggested output folder
}

// Desktop is what the window provides. Token keeps other programs' web pages off the local port.
type Desktop struct {
	Token string
	Host  string
	// Pick opens a native dialog and returns "" if it was dismissed. directory picks a folder.
	Pick func(directory bool) (string, error)
}

type Deps struct {
	DB       *sqlx.DB
	Auth     *auth.Auth
	Config   config.Config
	UI       fs.FS
	Store    store.Store
	Jobs     jobs.Service
	Queue    *queue.Manager
	Watcher  *watcher.Manager
	Settings *settings.Store
	Hardware *encoder.Detector
	Preview  *preview.Manager
	Runner   runner.Runner
	Hub      *events.Hub
	Logs     *logbuf.Buffer
	Sandbox  files.Sandbox
	Places   Places
	Desktop  *Desktop
}

type Server struct {
	db     *sqlx.DB
	auth   *auth.Auth
	config config.Config
	logins *limiter
	thumbs *thumbnails
	d      Deps
}

// New builds the handler. UI holds the built Angular app with index.html at its root.
func New(d Deps) http.Handler {
	s := &Server{db: d.DB, auth: d.Auth, config: d.Config, logins: newLimiter(), thumbs: newThumbnails(), d: d}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer, securityHeaders)
	switch {
	case d.Desktop != nil:
		r.Use(desktopOnly(*d.Desktop))
	case d.Config.AuthDisabled:
		r.Use(knownHost(d.Config.AllowedHosts))
	}

	r.Get("/healthz", s.health)

	r.Route("/api/v1", func(r chi.Router) {
		// Rejects cross-site writes (CSRF).
		r.Use(http.NewCrossOriginProtection().Handler)
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "not found") })

		// Public: the login page needs these.
		r.Get("/auth/status", s.authStatus)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Get("/appearance", s.getAppearance)

		// Workers sign in with their own kind of key.
		r.Route("/worker", func(r chi.Router) {
			r.Use(s.requireWorker)
			r.Post("/claim", s.workerClaim)
			r.Get("/jobs/{id}/source", s.workerSource)
			r.Post("/jobs/{id}/progress", s.workerProgress)
			r.Post("/jobs/{id}/fail", s.workerFail)
			r.Put("/jobs/{id}/result", s.workerResult)
		})

		// Everything else needs a session. Add your endpoints here.
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Put("/appearance", s.putAppearance)
			r.Get("/events", s.events)

			r.Get("/jobs", s.listJobs)
			r.Post("/jobs", s.createJobs)
			r.Delete("/jobs", s.clearQueue)
			r.Post("/jobs/bulk", s.bulkJobs)
			r.Post("/history/retry-failed", s.retryFailed)
			r.Post("/jobs/{id}/cancel", s.cancelJob)
			r.Post("/jobs/{id}/bump", s.bumpJob)
			r.Post("/jobs/{id}/requeue", s.requeueJob)
			r.Put("/queue", s.putQueue)
			r.Post("/preview", s.preview)
			r.Post("/scan-library", s.scanFolderContents)
			r.Post("/preview/test", s.startTest)
			r.Get("/preview/test/{id}", s.getTest)
			r.Delete("/preview/test/{id}", s.stopTest)
			r.Get("/preview/test/{id}/{which}", s.testFile)
			r.Get("/hardware", s.hardware)
			r.Get("/presets", s.listPresets)
			r.Post("/presets", s.savePreset)
			r.Delete("/presets/{id}", s.deletePreset)

			r.Get("/history", s.history)
			r.Delete("/history", s.clearHistory)
			r.Delete("/history/{id}", s.deleteHistory)
			r.Get("/reports", s.reports)
			r.Get("/logs", s.logLines)

			r.Get("/folders", s.listFolders)
			r.Post("/folders", s.saveFolder)
			r.Put("/folders/{id}", s.saveFolder)
			r.Delete("/folders/{id}", s.deleteFolder)
			r.Post("/folders/{id}/enabled", s.enableFolder)
			r.Post("/folders/{id}/scan", s.scanFolder)
			r.Post("/folders/{id}/forget", s.forgetFolder)

			r.Get("/files", s.listFiles)
			r.Delete("/files", s.deleteFile)
			r.Get("/files/thumbnail", s.thumbnail)
			r.Get("/files/download", s.download)
			r.Post("/uploads", s.upload)

			r.Get("/settings", s.getSettings)
			r.Put("/settings/engine", s.putEngine)
			r.Put("/settings/notifications", s.putNotifications)

			r.Post("/desktop/pick", s.pick)
			r.Get("/api-keys", s.listKeys)
			r.Post("/api-keys", s.createKey)
			r.Delete("/api-keys/{id}", s.deleteKey)
		})
	})

	r.Handle("/*", spa(d.UI))
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// knownHost stops DNS rebinding when there is no login: a rebound page arrives under its own
// domain name, never an IP address.
func knownHost(allowed []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			host = strings.Trim(host, "[]")
			known := host == "localhost" || net.ParseIP(host) != nil ||
				slices.ContainsFunc(allowed, func(a string) bool { return strings.EqualFold(a, host) })
			if !known && r.URL.Path != "/healthz" {
				writeError(w, http.StatusForbidden, "unknown host name: add it to ALLOWED_HOSTS")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

const desktopCookie = "reframe_window"

func desktopOnly(d Desktop) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != d.Host {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			if r.URL.Query().Get("token") == d.Token && r.URL.Path == "/" {
				http.SetCookie(w, &http.Cookie{Name: desktopCookie, Value: d.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}
			if c, err := r.Cookie(desktopCookie); err != nil || c.Value != d.Token {
				writeError(w, http.StatusUnauthorized, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// serverError logs the detail and keeps it out of the response.
func serverError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "something went wrong")
}

// fail answers with the message when the error is the caller's to fix.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	var bad settings.Invalid
	switch {
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, bad.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, files.ErrOutside):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		serverError(w, r, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

func done(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]string{"status": "ok"}) }
