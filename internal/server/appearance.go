package server

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/jdbnet/reframe/internal/database"
)

const accentSetting = "accent"

var hexColour = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type appearance struct {
	// Accent is #rrggbb, or empty for the built-in colour.
	Accent string `json:"accent"`
}

func (s *Server) getAppearance(w http.ResponseWriter, r *http.Request) {
	accent, err := database.Setting(s.db, accentSetting)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, appearance{Accent: accent})
}

func (s *Server) putAppearance(w http.ResponseWriter, r *http.Request) {
	var body appearance
	if !readJSON(w, r, &body) {
		return
	}
	body.Accent = strings.ToLower(body.Accent)
	if body.Accent != "" && !hexColour.MatchString(body.Accent) {
		writeError(w, http.StatusBadRequest, "accent must be a #rrggbb colour")
		return
	}
	if err := database.SetSetting(s.db, accentSetting, body.Accent); err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}
