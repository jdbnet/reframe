package server

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jdbnet/reframe/internal/remote"
)

func (s *Server) workerClaim(w http.ResponseWriter, r *http.Request) {
	var body remote.ClaimRequest
	if !readJSON(w, r, &body) {
		return
	}
	key, _ := apiKey(r)
	offer, ok, err := s.d.Queue.Claim(key.Name, body.Kinds)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, remote.Job{
		ID: offer.Job.ID, Lease: offer.Lease, Kind: offer.Job.Kind, Name: filepath.Base(offer.Ticket.Source),
		Size: offer.Job.OriginalSize, SourceExt: filepath.Ext(offer.Ticket.Source),
		OutputExt: filepath.Ext(offer.Ticket.OutputName()), Sections: offer.Ticket.Sections,
	})
}

// workerSource sends the file of a job the worker holds, and no other.
func (s *Server) workerSource(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	offer, err := s.d.Queue.Held(id, r.URL.Query().Get("lease"))
	if err != nil {
		fail(w, r, err)
		return
	}
	f, err := os.Open(offer.Ticket.Source)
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
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func (s *Server) workerProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body remote.Progress
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.d.Queue.Report(id, r.URL.Query().Get("lease"), body.Progress); err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}

func (s *Server) workerFail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body remote.Failure
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.d.Queue.Failed(id, r.URL.Query().Get("lease"), body.Command, errors.New(body.Error)); err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}

func (s *Server) workerResult(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	lease := r.URL.Query().Get("lease")
	offer, err := s.d.Queue.Held(id, lease)
	if err != nil {
		fail(w, r, err)
		return
	}
	// Room for lossless conversions, which can be several times the size of what they read.
	limit := offer.Job.OriginalSize*12 + 2<<30
	header := func(name string) string {
		v, _ := base64.StdEncoding.DecodeString(r.Header.Get(name))
		return string(v)
	}
	err = s.d.Queue.Receive(id, lease, header(remote.NoteHeader), header(remote.CommandHeader), func(path string) error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, limit))
		return errors.Join(err, f.Close())
	})
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeError(w, http.StatusRequestEntityTooLarge, "the converted file is too large to accept")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}
