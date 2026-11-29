// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/notify"
	"github.com/jdbnet/reframe/internal/queue"
	"github.com/jdbnet/reframe/internal/version"
	"github.com/jdbnet/reframe/internal/watcher"
	"github.com/jdbnet/reframe/internal/watchrule"
)

//go:embed all:dist
var distFS embed.FS

type EngineSettings struct {
	FFmpegPath string `json:"ffmpeg_path"`
	TempDir    string `json:"temp_dir"`
	Workers    int    `json:"workers"`
	Threads    int    `json:"threads"`
	MinFreeGB  int    `json:"min_free_gb"`
}

type Server struct {
	DB             *gorm.DB
	Queue          *queue.Manager
	Watch          *watcher.Manager
	Mode           string
	Token          string
	ListenHost     string
	AuthUser       string
	AuthPass       string
	BrowseRoots    []string
	ReadOnlyEngine bool
	Engine         func() EngineSettings
	Notify         func() notify.Options
	SaveEngine     func(EngineSettings, notify.Options) error
	hub            *sseHub
	sessions       map[string]time.Time
	sessionMu      sync.Mutex
}

func New(s *Server) *Server {
	s.hub = newHub()
	s.sessions = map[string]time.Time{}
	if s.Queue != nil {
		s.Queue.Events = s
	}
	return s
}

func (s *Server) JobUpdated(job db.Job) { s.hub.broadcast("job", job) }
func (s *Server) Progress(id uint, progress float64) {
	s.hub.broadcast("progress", map[string]any{"id": id, "progress": progress})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", s.status)
	mux.HandleFunc("/api/capabilities", s.capabilities)
	mux.HandleFunc("/api/login", s.login)
	mux.HandleFunc("/api/logout", s.logout)
	mux.HandleFunc("/api/events", s.events)
	mux.HandleFunc("/api/jobs", s.jobs)
	mux.HandleFunc("/api/jobs/", s.jobAction)
	mux.HandleFunc("/api/folders", s.folders)
	mux.HandleFunc("/api/folders/", s.folderAction)
	mux.HandleFunc("/api/fs/list", s.fsList)
	mux.HandleFunc("/api/settings", s.settings)
	mux.HandleFunc("/api/ffmpeg/preview", s.preview)
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		sub = distFS
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(sub, path); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
	return s.wrap(mux)
}

func (s *Server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Mode == "desktop" {
			if s.ListenHost != "" && !hostOK(r.Host, s.ListenHost) {
				http.Error(w, "forbidden host", http.StatusForbidden)
				return
			}
			origin := r.Header.Get("Origin")
			if origin != "" && !originOK(origin, s.ListenHost) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
			if q := r.URL.Query().Get("token"); q != "" && q == s.Token {
				http.SetCookie(w, &http.Cookie{Name: "reframe_token", Value: s.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			c, _ := r.Cookie("reframe_token")
			if (c == nil || c.Value != s.Token) && r.URL.Query().Get("token") != s.Token {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if s.Mode == "server" && s.AuthUser != "" && !s.public(r) && !s.sessionOK(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) public(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/login", "/api/status", "/api/capabilities":
		return true
	default:
		return !strings.HasPrefix(r.URL.Path, "/api/")
	}
}

func (s *Server) sessionOK(r *http.Request) bool {
	c, err := r.Cookie("reframe_session")
	if err != nil {
		return false
	}
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	_, ok := s.sessions[c.Value]
	return ok
}

func hostOK(got, want string) bool {
	return strings.EqualFold(got, want)
}

func originOK(origin, host string) bool {
	origin = strings.TrimRight(origin, "/")
	return origin == "http://"+host || origin == "https://"+host
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	var pending, active int64
	s.DB.Model(&db.Job{}).Where("status = ?", model.StatusPending).Count(&pending)
	s.DB.Model(&db.Job{}).Where("status = ?", model.StatusProcessing).Count(&active)
	writeJSON(w, map[string]any{"version": version.Version, "pending": pending, "active": active, "mode": s.Mode})
}

func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"native_dialogs": s.Mode == "desktop",
		"auth_required":  s.Mode == "server" && s.AuthUser != "",
		"mode":           s.Mode,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.AuthUser == "" || body.Username != s.AuthUser || body.Password != s.AuthPass {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	token := hex.EncodeToString(buf)
	s.sessionMu.Lock()
	s.sessions[token] = time.Now()
	s.sessionMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "reframe_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("reframe_session"); err == nil {
		s.sessionMu.Lock()
		delete(s.sessions, c.Value)
		s.sessionMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "reframe_session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, cancel := s.hub.subscribe()
	defer cancel()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = w.Write([]byte("event: " + msg.event + "\ndata: " + msg.data + "\n\n"))
			fl.Flush()
		case <-ping.C:
			_, _ = w.Write([]byte("event: ping\ndata: {}\n\n"))
			fl.Flush()
		}
	}
}

func (s *Server) jobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		status := r.URL.Query().Get("status")
		q := s.DB.Order("created_at desc")
		if status != "" {
			q = q.Where("status = ?", status)
		}
		var rows []db.Job
		if err := q.Limit(500).Find(&rows).Error; err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, rows)
	case http.MethodPost:
		var body struct {
			Paths            []string           `json:"paths"`
			OutputMode       string             `json:"output_mode"`
			OutputDir        string             `json:"output_dir"`
			ConfirmOverwrite bool               `json:"confirm_overwrite"`
			Image            model.ImageSection `json:"image"`
			Audio            model.AudioSection `json:"audio"`
			Video            model.VideoSection `json:"video"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Mode == "server" {
			for _, p := range body.Paths {
				if !s.allowedPath(p) {
					http.Error(w, "path is outside browse roots", http.StatusForbidden)
					return
				}
			}
			if body.OutputDir != "" && !s.allowedPath(body.OutputDir) {
				http.Error(w, "output directory is outside browse roots", http.StatusForbidden)
				return
			}
		}
		created, err := jobs.EnqueuePaths(s.DB, body.Paths, body.OutputMode, body.OutputDir, model.Sections{Image: body.Image, Audio: body.Audio, Video: body.Video}, body.ConfirmOverwrite)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Queue != nil {
			s.Queue.Trigger()
		}
		writeJSON(w, created)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (s *Server) jobAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
	parts := strings.Split(rest, "/")
	id, err := strconv.Atoi(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch action {
	case "cancel":
		if err := s.Queue.Cancel(uint(id)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	case "requeue":
		var job db.Job
		if err := s.DB.First(&job, id).Error; err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		sections, err := job.Sections()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		next, err := jobs.BuildJob(job.SourcePath, job.Root, job.OutputMode, filepath.Dir(job.OutputPath), job.Kind, sections, job.WatchFolderID, true, 5)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if job.OutputMode == model.ModeDirectory {
			next.OutputPath = job.OutputPath
		}
		if err := s.DB.Create(&next).Error; err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.Queue.Trigger()
		writeJSON(w, next)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) folders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var rows []db.WatchFolder
		if err := s.DB.Order("path").Find(&rows).Error; err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, rows)
	case http.MethodPost:
		folder, confirm, err := decodeFolder(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Mode == "server" && !s.allowedPath(folder.Path) {
			http.Error(w, "path is outside browse roots", http.StatusForbidden)
			return
		}
		if s.Mode == "server" && folder.OutputDir != "" && !s.allowedPath(folder.OutputDir) {
			http.Error(w, "output directory is outside browse roots", http.StatusForbidden)
			return
		}
		saved, err := jobs.SaveFolder(s.DB, folder, confirm)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Watch != nil {
			s.Watch.Reload()
		}
		writeJSON(w, saved)
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (s *Server) folderAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/folders/")
	parts := strings.Split(rest, "/")
	id64, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	id := uint(id64)
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodPut && action == "":
		folder, confirm, err := decodeFolder(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		folder.ID = id
		if s.Mode == "server" && folder.OutputDir != "" && !s.allowedPath(folder.OutputDir) {
			http.Error(w, "output directory is outside browse roots", http.StatusForbidden)
			return
		}
		saved, err := jobs.SaveFolder(s.DB, folder, confirm)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Watch != nil {
			s.Watch.Reload()
		}
		writeJSON(w, saved)
	case r.Method == http.MethodPost && action == "enabled":
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.DB.Model(&db.WatchFolder{}).Where("id = ?", id).Update("enabled", body.Enabled).Error; err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Watch != nil {
			s.Watch.Reload()
		}
		writeJSON(w, map[string]any{"ok": true})
	case r.Method == http.MethodDelete && action == "":
		if err := s.DB.Delete(&db.WatchFolder{}, id).Error; err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if s.Watch != nil {
			s.Watch.Reload()
		}
		writeJSON(w, map[string]any{"ok": true})
	case r.Method == http.MethodPost && action == "scan":
		force := r.URL.Query().Get("force") == "1"
		n, err := s.Watch.Scan(id, force)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"files": n, "force": force})
	case r.Method == http.MethodDelete && action == "history":
		if err := db.ClearHistory(s.DB, id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) fsList(w http.ResponseWriter, r *http.Request) {
	if s.Mode != "server" {
		http.Error(w, "path browser is for the server build", http.StatusNotFound)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeJSON(w, map[string]any{"path": "", "entries": s.BrowseRoots})
		return
	}
	if !s.allowedPath(path) {
		http.Error(w, "path is outside browse roots", http.StatusForbidden)
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type entry struct {
		Name  string `json:"name"`
		Path  string `json:"path"`
		IsDir bool   `json:"is_dir"`
	}
	out := []entry{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, entry{Name: e.Name(), Path: filepath.Join(path, e.Name()), IsDir: e.IsDir()})
	}
	writeJSON(w, map[string]any{"path": path, "entries": out})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.settingsView())
	case http.MethodPut:
		var body settingsView
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = db.SetSetting(s.DB, "accent_color", body.Accent)
		_ = db.SetSetting(s.DB, "queue_paused", boolStr(body.Paused))
		_ = db.SetSetting(s.DB, "encode_window_start", body.WindowStart)
		_ = db.SetSetting(s.DB, "encode_window_end", body.WindowEnd)
		if !s.ReadOnlyEngine && s.SaveEngine != nil {
			if err := s.SaveEngine(body.Engine, body.Notifications); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		writeJSON(w, s.settingsView())
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

type settingsView struct {
	Engine         EngineSettings `json:"engine"`
	Notifications  notify.Options `json:"notifications"`
	Accent         string         `json:"accent"`
	Paused         bool           `json:"paused"`
	WindowStart    string         `json:"window_start"`
	WindowEnd      string         `json:"window_end"`
	ReadOnlyEngine bool           `json:"read_only_engine"`
}

func (s *Server) settingsView() settingsView {
	eng := EngineSettings{}
	if s.Engine != nil {
		eng = s.Engine()
	}
	n := notify.Options{}
	if s.Notify != nil {
		n = s.Notify()
	}
	accent := db.GetSetting(s.DB, "accent_color", "#1ebe8a")
	return settingsView{
		Engine: eng, Notifications: n, Accent: accent,
		Paused:         db.GetSetting(s.DB, "queue_paused", "") == "1",
		WindowStart:    db.GetSetting(s.DB, "encode_window_start", ""),
		WindowEnd:      db.GetSetting(s.DB, "encode_window_end", ""),
		ReadOnlyEngine: s.ReadOnlyEngine,
	}
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind  string             `json:"kind"`
		Audio model.AudioSection `json:"audio"`
		Video model.VideoSection `json:"video"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	threads := 0
	if s.Engine != nil {
		threads = s.Engine().Threads
	}
	var args []string
	if body.Kind == model.KindAudio {
		args = encoder.BuildAudioArgs("input", "output", encoder.AudioEncodeOptions{
			Codec: body.Audio.Codec, Bitrate: body.Audio.Bitrate, Container: body.Audio.Container,
			CustomFlags: body.Audio.CustomFlags, Threads: threads,
		})
	} else {
		args = encoder.BuildVideoArgs("input", "output", encoder.VideoEncodeOptions{
			TargetResolution: body.Video.Resolution, VideoCodec: body.Video.VideoCodec, AudioCodec: body.Video.AudioCodec,
			CRF: body.Video.CRF, Preset: body.Video.Preset, Tune: body.Video.Tune, Profile: body.Video.Profile,
			Container: body.Video.Container, CustomFlags: body.Video.CustomFlags,
			OriginalWidth: 3840, OriginalHeight: 2160, KeepExtraStreams: body.Video.KeepExtraStreams, Threads: threads,
		})
	}
	writeJSON(w, map[string]any{"command": "ffmpeg " + strings.Join(args, " ")})
}

func (s *Server) allowedPath(path string) bool {
	if len(s.BrowseRoots) == 0 {
		return false
	}
	path = filepath.Clean(path)
	for _, root := range s.BrowseRoots {
		root = filepath.Clean(root)
		if path == root || watchrule.StrictlyInside(root, path) {
			return true
		}
	}
	return false
}

func decodeFolder(r *http.Request) (db.WatchFolder, bool, error) {
	var body struct {
		db.WatchFolder
		ConfirmOverwrite bool `json:"confirm_overwrite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return db.WatchFolder{}, false, err
	}
	return body.WatchFolder, body.ConfirmOverwrite, nil
}

func boolStr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
