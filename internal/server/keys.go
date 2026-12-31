package server

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jdbnet/reframe/internal/settings"
)

type keyContext struct{}

// apiKey is the key a request was made with, if any.
func apiKey(r *http.Request) (settings.Key, bool) {
	k, ok := r.Context().Value(keyContext{}).(settings.Key)
	return k, ok
}

func bearer(r *http.Request) (string, bool) {
	return strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// clientRoutes are all an API key can reach: enough to queue files and follow them, and
// nothing that reads or changes settings.
var clientRoutes = []string{
	"GET /api/v1/jobs", "POST /api/v1/jobs", "GET /api/v1/history", "GET /api/v1/presets", "POST /api/v1/uploads",
	"GET /api/v1/reports",
}

// requireAuth accepts a signed-in session, or a client API key on the routes meant for it.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if secret, ok := bearer(r); ok {
			key, ok := s.d.Settings.CheckKey(secret)
			switch {
			case !ok:
				writeError(w, http.StatusUnauthorized, "unknown API key")
			case key.Role != settings.RoleClient || !slices.Contains(clientRoutes, r.Method+" "+r.URL.Path):
				writeError(w, http.StatusForbidden, "this API key cannot do that")
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyContext{}, key)))
			}
			return
		}
		if _, ok := s.auth.User(r); !ok {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireWorker accepts only a worker key, even where there is no sign-in.
func (s *Server) requireWorker(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret, _ := bearer(r)
		key, ok := s.d.Settings.CheckKey(secret)
		if !ok || key.Role != settings.RoleWorker {
			writeError(w, http.StatusUnauthorized, "a worker key is needed")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyContext{}, key)))
	})
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.d.Settings.Keys()
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	secret, err := s.d.Settings.CreateKey(body.Name, body.Role)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": secret})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	if err := s.d.Settings.DeleteKey(chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}
