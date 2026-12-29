package server

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jdbnet/reframe/internal/version"
)

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	username, ok := s.auth.User(r)
	resp := map[string]any{
		"authRequired": s.auth.Required(), "authenticated": ok, "username": username,
		"desktop": s.d.Desktop != nil,
	}
	if ok {
		resp["version"] = version.Version
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ip := s.clientIP(r)
	if !s.logins.allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too many failed attempts, try again in a minute")
		return
	}
	if !s.auth.Check(body.Username, body.Password) {
		s.logins.fail(ip)
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err := s.auth.Start(w, r, body.Username); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.End(w, r); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.config.TrustProxy {
		// The last entry is the one our own proxy added; earlier ones can be forged.
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

const (
	maxFailures   = 10
	failureWindow = time.Minute
)

// limiter counts recent failed logins per address.
type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLimiter() *limiter { return &limiter{failures: map[string][]time.Time{}} }

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-failureWindow)
	for k, times := range l.failures {
		if times[len(times)-1].Before(cutoff) {
			delete(l.failures, k)
		}
	}
	recent := 0
	for _, t := range l.failures[key] {
		if t.After(cutoff) {
			recent++
		}
	}
	return recent < maxFailures
}

func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	times := append(l.failures[key], time.Now())
	l.failures[key] = times[max(0, len(times)-maxFailures):]
}
