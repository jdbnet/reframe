package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/disintegration/imaging"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
)

type entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
}

// Only this many image headers are read per listing, to keep big folders on a share quick.
const measureLimit = 300

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"path": "", "roots": s.d.Sandbox.Roots, "places": s.d.Places, "entries": []entry{}})
		return
	}
	real, err := s.d.Sandbox.Check(path)
	if err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	list, err := os.ReadDir(real)
	if err != nil {
		writeError(w, http.StatusBadRequest, "that folder cannot be read")
		return
	}
	entries, measured := []entry{}, 0
	for _, e := range list {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(real, e.Name())
		if e.Type()&fs.ModeSymlink != 0 {
			if _, err := s.d.Sandbox.Check(full); err != nil {
				continue
			}
		}
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		item := entry{Name: e.Name(), Path: full, Dir: info.IsDir(), Modified: info.ModTime().UnixMilli()}
		if !item.Dir {
			if !classify.MediaName(full) {
				continue
			}
			item.Size, item.Kind = info.Size(), classify.Kind(full, "")
			if item.Kind == model.KindImage && measured < measureLimit {
				measured++
				if _, cfg, err := image.Info(full); err == nil {
					item.Width, item.Height = cfg.Width, cfg.Height
				}
			}
		}
		entries = append(entries, item)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"path": real, "parent": s.d.Sandbox.Parent(real), "roots": s.d.Sandbox.Roots, "places": s.d.Places, "entries": entries,
	})
}

// mediaFile checks that the query names a media file the app may read.
func (s *Server) mediaFile(w http.ResponseWriter, r *http.Request) (string, os.FileInfo, bool) {
	real, err := s.d.Sandbox.Check(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusForbidden, "that file is not available")
		return "", nil, false
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() || !classify.MediaName(real) {
		writeError(w, http.StatusNotFound, "not found")
		return "", nil, false
	}
	return real, info, true
}

const thumbSize = 320

type thumbnails struct {
	mu    sync.Mutex
	cache map[string][]byte
	// slots limits how many are made at once.
	slots chan struct{}
}

func newThumbnails() *thumbnails {
	return &thumbnails{cache: map[string][]byte{}, slots: make(chan struct{}, 3)}
}

func (s *Server) thumbnail(w http.ResponseWriter, r *http.Request) {
	path, info, ok := s.mediaFile(w, r)
	if !ok {
		return
	}
	t := s.thumbs
	key := fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano())
	t.mu.Lock()
	data, hit := t.cache[key]
	t.mu.Unlock()
	if !hit {
		select {
		case t.slots <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		var err error
		data, err = s.makeThumbnail(r.Context(), path)
		<-t.slots
		if err != nil {
			writeError(w, http.StatusNotFound, "no preview")
			return
		}
		t.mu.Lock()
		if len(t.cache) >= 2000 {
			clear(t.cache)
		}
		t.cache[key] = data
		t.mu.Unlock()
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(data)
}

func (s *Server) makeThumbnail(ctx context.Context, path string) ([]byte, error) {
	switch classify.Kind(path, "") {
	case model.KindImage:
		img, _, err := image.DecodeFile(path)
		if err != nil {
			return nil, err
		}
		small := imaging.Fit(img, thumbSize, thumbSize, imaging.Linear)
		// Flattened on grey so transparent pictures stay visible in either theme.
		flat := imaging.Overlay(imaging.New(small.Bounds().Dx(), small.Bounds().Dy(), image.Grey), small, small.Bounds().Min, 1)
		var buf bytes.Buffer
		err = jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 75})
		return buf.Bytes(), err
	case model.KindVideo:
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		grab := func(seek string) ([]byte, error) {
			cmd := exec.CommandContext(ctx, s.config.FFmpegPath, "-nostdin", "-loglevel", "error",
				"-protocol_whitelist", "file,crypto,data", "-ss", seek, "-i", path, "-frames:v", "1",
				"-vf", fmt.Sprintf("scale=%d:-2", thumbSize), "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
			return cmd.Output()
		}
		out, err := grab("3")
		if err != nil || len(out) == 0 {
			out, err = grab("0")
		}
		if err == nil && len(out) == 0 {
			err = errors.New("no frame")
		}
		return out, err
	default:
		return nil, errors.New("no preview for audio")
	}
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	path, info, ok := s.mediaFile(w, r)
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		serverError(w, r, err)
		return
	}
	defer f.Close()
	// Always an attachment, so nothing uploaded is ever rendered on the app's origin.
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// deleteFile only removes what the app itself holds: uploads and the default output folder.
func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) {
	path, _, ok := s.mediaFile(w, r)
	if !ok {
		return
	}
	own := s.d.Places.Uploads != "" && (files.Within(s.d.Places.Uploads, path) || files.Within(s.d.Places.Output, path))
	if !own {
		writeError(w, http.StatusForbidden, "only uploads and converted files can be deleted here")
		return
	}
	if err := os.Remove(path); err != nil {
		serverError(w, r, err)
		return
	}
	done(w)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if s.d.Places.Uploads == "" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	limit := int64(s.config.MaxUploadMB) << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if r.ContentLength > 0 {
		var st syscall.Statfs_t
		if err := syscall.Statfs(s.d.Places.Uploads, &st); err == nil && int64(st.Bavail)*int64(st.Bsize) < r.ContentLength {
			writeError(w, http.StatusInsufficientStorage, "not enough disk space")
			return
		}
	}
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "not an upload")
		return
	}
	saved := []string{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			uploadError(w, r, err, s.config.MaxUploadMB)
			return
		}
		if part.FileName() == "" {
			continue
		}
		name := strings.TrimLeft(filepath.Base(part.FileName()), ".")
		if name == "" || len(name) > 200 || !classify.MediaName(name) {
			writeError(w, http.StatusBadRequest, "only images, audio and video can be uploaded")
			return
		}
		path, err := saveUpload(s.d.Places.Uploads, name, part)
		if err != nil {
			uploadError(w, r, err, s.config.MaxUploadMB)
			return
		}
		saved = append(saved, path)
	}
	writeJSON(w, http.StatusOK, map[string]any{"paths": saved})
}

func uploadError(w http.ResponseWriter, r *http.Request, err error, maxMB int) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("uploads are limited to %d MB", maxMB))
		return
	}
	serverError(w, r, err)
}

func saveUpload(dir, name string, src io.Reader) (string, error) {
	tmp, err := os.CreateTemp(dir, ".upload-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, src)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		candidate := filepath.Join(dir, name)
		if n > 1 {
			candidate = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, n, ext))
		}
		err := os.Link(tmp.Name(), candidate)
		if err == nil {
			return candidate, nil
		}
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if _, serr := os.Lstat(candidate); errors.Is(serr, os.ErrNotExist) {
			return candidate, os.Rename(tmp.Name(), candidate)
		}
	}
	return "", errors.New("no free name for the upload")
}
