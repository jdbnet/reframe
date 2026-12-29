package server

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/model"
)

// scanLimit keeps a scan to something that finishes while someone is watching.
const scanLimit = 3000

type scanGroup struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
}

type scanReport struct {
	Files      int `json:"files"`
	Convert    int `json:"convert"`
	Skip       int `json:"skip"`
	Unreadable int `json:"unreadable"`
	// ConvertSize is what the files to convert take now, and Estimate what they might after.
	ConvertSize int64       `json:"convertSize"`
	Estimate    int64       `json:"estimate"`
	Truncated   bool        `json:"truncated"`
	Groups      []scanGroup `json:"groups"`
	// Samples is the largest file of each kind that would be converted, to try settings on.
	Samples map[string]string `json:"samples"`
}

// scanFolderContents says what is in a folder and what converting it might save.
func (s *Server) scanFolderContents(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string         `json:"path"`
		Profile model.Sections `json:"profile"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	root, err := s.d.Sandbox.Check(body.Path)
	if err != nil {
		fail(w, r, err)
		return
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, "choose a folder")
		return
	}
	if err := body.Profile.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := s.scan(r.Context(), root, body.Profile)
	if err != nil {
		// The page went away.
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) scan(ctx context.Context, root string, profile model.Sections) (scanReport, error) {
	type found struct{ path, kind string }
	var list []found
	report := scanReport{Groups: []scanGroup{}, Samples: map[string]string{}}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || path == root {
			return nil
		}
		// Hidden files are passed over, as are links, which could lead out of the allowed folders.
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || classify.IgnoredName(path) || !classify.MediaName(path) {
			return nil
		}
		if _, err := s.d.Sandbox.Check(path); err != nil {
			return nil
		}
		kind := classify.Kind(path, "")
		if kind == "" || !profile.SectionEnabled(kind) {
			return nil
		}
		if len(list) == scanLimit {
			report.Truncated = true
			return filepath.SkipAll
		}
		list = append(list, found{path, kind})
		return nil
	})
	if err != nil {
		return report, err
	}

	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		groups = map[scanGroup]*scanGroup{}
		sizes  = map[string]int64{}
		next   = make(chan found)
	)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range next {
				a, err := s.d.Runner.Assess(f.path, f.kind, profile)
				mu.Lock()
				report.Files++
				switch {
				case err != nil:
					report.Unreadable++
				case a.Skip:
					report.Skip++
				default:
					report.Convert++
					report.ConvertSize += a.Size
					report.Estimate += a.Estimate
					if a.Size > sizes[f.kind] {
						sizes[f.kind], report.Samples[f.kind] = a.Size, f.path
					}
				}
				if err == nil {
					key := scanGroup{Kind: f.kind, Label: a.Group}
					g := groups[key]
					if g == nil {
						g = &scanGroup{Kind: f.kind, Label: a.Group}
						groups[key] = g
					}
					g.Files++
					g.Size += a.Size
				}
				mu.Unlock()
			}
		}()
	}
	for _, f := range list {
		if ctx.Err() != nil {
			break
		}
		next <- f
	}
	close(next)
	wg.Wait()
	for _, g := range groups {
		report.Groups = append(report.Groups, *g)
	}
	slices.SortFunc(report.Groups, func(a, b scanGroup) int { return int(min(1, max(-1, b.Size-a.Size))) })
	return report, ctx.Err()
}
