package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/runner"
)

// previewTypes are the only types a test file is ever served as, none of which can run script.
var previewTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".bmp": "image/bmp", ".ico": "image/x-icon", ".avif": "image/avif",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".opus": "audio/ogg", ".ogg": "audio/ogg", ".flac": "audio/flac", ".wav": "audio/wav",
}

func (s *Server) startTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string         `json:"path"`
		Profile model.Sections `json:"profile"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	source, err := s.d.Sandbox.Check(body.Path)
	if err != nil {
		fail(w, r, err)
		return
	}
	kind := classify.Kind(source, encoder.ProbeBin(s.config.FFmpegPath))
	if info, err := os.Stat(source); err != nil || info.IsDir() || kind == "" {
		writeError(w, http.StatusBadRequest, "choose an image, audio or video file")
		return
	}
	if !body.Profile.SectionEnabled(kind) {
		writeError(w, http.StatusBadRequest, "turn on settings for this type of file first")
		return
	}
	body.Profile.Image.Enabled = kind == model.KindImage
	body.Profile.Audio.Enabled = kind == model.KindAudio
	body.Profile.Video.Enabled = kind == model.KindVideo
	if err := body.Profile.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ext := jobs.OutputExt(kind, body.Profile)
	if ext == "" {
		ext = filepath.Ext(source)
	}
	engine := s.d.Settings.Engine()
	limits := runner.Limits{Cores: engine.Cores, MinFree: int64(engine.MinFreeGB) << 30}
	id, err := s.d.Preview.Start(source, kind, body.Profile, ext, limits)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) getTest(w http.ResponseWriter, r *http.Request) {
	test, err := s.d.Preview.Get(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, test)
}

func (s *Server) stopTest(w http.ResponseWriter, r *http.Request) {
	if _, err := s.d.Preview.Get(chi.URLParam(r, "id")); err == nil {
		s.d.Preview.Stop()
	}
	done(w)
}

func (s *Server) testFile(w http.ResponseWriter, r *http.Request) {
	path, err := s.d.Preview.File(chi.URLParam(r, "id"), chi.URLParam(r, "which"))
	if err != nil {
		fail(w, r, err)
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	// A picture is described by what is in it, not what it is called.
	if format, err := image.SniffFormat(path); err == nil {
		if sniffed := "." + string(format); previewTypes[sniffed] != "" {
			ext = sniffed
		}
	}
	kind := previewTypes[ext]
	if kind == "" {
		kind = "application/octet-stream"
	}
	f, err := os.Open(path)
	if err != nil {
		fail(w, r, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "sandbox")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
