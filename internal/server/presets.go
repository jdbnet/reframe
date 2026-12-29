package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/jdbnet/reframe/internal/model"
)

func (s *Server) listPresets(w http.ResponseWriter, r *http.Request) {
	list, err := s.d.Settings.Presets()
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) savePreset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string         `json:"name"`
		Profile model.Sections `json:"profile"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	preset, err := s.d.Settings.SavePreset(body.Name, body.Profile)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preset)
}

func (s *Server) deletePreset(w http.ResponseWriter, r *http.Request) {
	if err := s.d.Settings.DeletePreset(chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}
