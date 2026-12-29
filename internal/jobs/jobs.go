// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package jobs turns files and folders into queued work.
package jobs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/output"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
)

// maxBatch stops one request from walking a whole disk into the queue.
const maxBatch = 10000

type Service struct {
	Store   store.Store
	Sandbox files.Sandbox
}

type invalid = settings.Invalid

// OutputExt is the extension the settings produce, or "" to keep the source's.
func OutputExt(kind string, s model.Sections) string {
	switch kind {
	case model.KindImage:
		f, ok := image.ParseFormat(s.Image.Format)
		if !ok {
			return ""
		}
		return f.Extension()
	case model.KindAudio:
		return encoder.AudioExtension(s.Audio.Container, s.Audio.Codec)
	case model.KindVideo:
		return encoder.VideoExtension(s.Video.Container)
	default:
		return ""
	}
}

// Build prepares a job without saving it.
func Build(source, root, mode, outputDir, kind string, sections model.Sections, folderID *int64, force bool) (store.Job, error) {
	dest, err := output.Destination(source, root, outputDir, mode, OutputExt(kind, sections))
	if err != nil {
		return store.Job{}, invalid(err.Error())
	}
	info, err := os.Stat(source)
	if err != nil {
		return store.Job{}, err
	}
	b, err := json.Marshal(sections)
	if err != nil {
		return store.Job{}, err
	}
	return store.Job{
		Kind: kind, SourcePath: source, OutputPath: dest, OutputMode: mode, FolderID: folderID,
		Settings: string(b), Status: model.StatusPending, OriginalSize: info.Size(), Force: force,
	}, nil
}

type Request struct {
	Paths            []string       `json:"paths"`
	OutputMode       string         `json:"outputMode"`
	OutputDir        string         `json:"outputDir"`
	ConfirmOverwrite bool           `json:"confirmOverwrite"`
	Profile          model.Sections `json:"profile"`
}

// output checks the mode and folder shared by one-off jobs and watch folders.
func (s Service) output(mode, dir string, confirmed bool) (string, error) {
	switch mode {
	case model.ModeOverwrite:
		if !confirmed {
			return "", invalid("overwrite needs confirming")
		}
		return "", nil
	case model.ModeDirectory:
		if dir == "" {
			return "", invalid("choose an output folder")
		}
		real, err := s.Sandbox.Check(dir)
		if err != nil {
			return "", invalid("output folder: " + err.Error())
		}
		return real, nil
	default:
		return "", invalid("unknown output mode")
	}
}

// Enqueue queues every chosen file, and every matching file inside chosen folders.
func (s Service) Enqueue(req Request) (int, error) {
	if err := req.Profile.Validate(); err != nil {
		return 0, invalid(err.Error())
	}
	outputDir, err := s.output(req.OutputMode, req.OutputDir, req.ConfirmOverwrite)
	if err != nil {
		return 0, err
	}
	// Collect first, so a bad path queues nothing and outputs are not picked up mid-walk.
	var found []store.Job
	seen := map[string]bool{}
	add := func(path, root string) error {
		real, err := s.Sandbox.Check(path)
		if err != nil {
			return invalid(filepath.Base(path) + ": " + err.Error())
		}
		kind := classify.Kind(real, "")
		if seen[real] || kind == "" || !req.Profile.SectionEnabled(kind) {
			return nil
		}
		seen[real] = true
		job, err := Build(real, root, req.OutputMode, outputDir, kind, req.Profile, nil, false)
		if err != nil {
			return err
		}
		if found = append(found, job); len(found) > maxBatch {
			return invalid("that is more than 10,000 files; choose fewer")
		}
		return nil
	}
	for _, p := range req.Paths {
		real, err := s.Sandbox.Check(p)
		if err != nil {
			return 0, invalid(filepath.Base(p) + ": " + err.Error())
		}
		info, err := os.Stat(real)
		if err != nil {
			return 0, invalid(filepath.Base(p) + " cannot be read")
		}
		if !info.IsDir() {
			if err := add(real, filepath.Dir(real)); err != nil {
				return 0, err
			}
			continue
		}
		err = filepath.WalkDir(real, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if path != real && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || classify.IgnoredName(path) {
				return nil
			}
			// A link pointing out of the allowed folders is left alone.
			if _, err := s.Sandbox.Check(path); err != nil {
				return nil
			}
			return add(path, real)
		})
		if err != nil {
			return 0, err
		}
	}
	if len(found) == 0 {
		return 0, invalid("no files there match the types you turned on")
	}
	for i := range found {
		if err := s.Store.CreateJob(&found[i]); err != nil {
			return i, err
		}
	}
	return len(found), nil
}

// Requeue runs a finished job again, ignoring the skip checks.
func (s Service) Requeue(id int64) (store.Job, error) {
	old, err := s.Store.Job(id)
	if err != nil {
		return old, err
	}
	if old.Status == model.StatusPending || old.Status == model.StatusProcessing {
		return old, invalid("that job is already queued")
	}
	next := old
	next.ID, next.Status, next.Priority, next.Force, next.CreatedAt = 0, model.StatusPending, 0, true, 0
	next.StartedAt, next.FinishedAt, next.OutputSize, next.Progress = 0, 0, 0, 0
	next.Detail, next.Error, next.Command, next.ResultPath = "", "", "", ""
	// Overwrite with a new extension removes the original, so start from what replaced it.
	if _, err := os.Stat(next.SourcePath); errors.Is(err, os.ErrNotExist) && old.OutputMode == model.ModeOverwrite && old.ResultPath != "" {
		next.SourcePath, next.OutputPath = old.ResultPath, old.ResultPath
	}
	if _, err := os.Stat(next.SourcePath); err != nil {
		return old, invalid("the source file no longer exists")
	}
	return next, s.Store.CreateJob(&next)
}

type FolderInput struct {
	Path             string         `json:"path"`
	Enabled          bool           `json:"enabled"`
	OutputMode       string         `json:"outputMode"`
	OutputDir        string         `json:"outputDir"`
	ConfirmOverwrite bool           `json:"confirmOverwrite"`
	Profile          model.Sections `json:"profile"`
	// NewOnly leaves what is already in the folder alone. It only applies when creating one.
	NewOnly bool `json:"newOnly"`
}

// SaveFolder creates a watch folder when id is zero and otherwise updates it.
func (s Service) SaveFolder(id int64, in FolderInput) (store.Folder, error) {
	var folder store.Folder
	if id != 0 {
		var err error
		if folder, err = s.Store.Folder(id); err != nil {
			return folder, err
		}
	}
	if err := in.Profile.Validate(); err != nil {
		return folder, invalid(err.Error())
	}
	if in.Path == "" {
		return folder, invalid("choose a folder to watch")
	}
	path, err := s.Sandbox.Check(in.Path)
	if err != nil {
		return folder, invalid("watch folder: " + err.Error())
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return folder, invalid("that folder does not exist")
	}
	// Staying in overwrite does not ask again.
	confirmed := in.ConfirmOverwrite || (folder.OutputMode == model.ModeOverwrite && folder.Path == path)
	outputDir, err := s.output(in.OutputMode, in.OutputDir, confirmed)
	if err != nil {
		return folder, err
	}
	others, err := s.Store.Folders()
	if err != nil {
		return folder, err
	}
	for _, o := range others {
		if o.ID == id {
			continue
		}
		if o.Path == path {
			return folder, invalid("that folder is already watched")
		}
		// Two folders feeding each other would convert for ever.
		if outputDir != "" && o.OutputDir != "" && files.Within(o.Path, outputDir) && files.Within(path, o.OutputDir) {
			return folder, invalid("this folder and " + o.Path + " would send files back to each other")
		}
	}
	folder.Path, folder.Enabled, folder.OutputMode, folder.OutputDir, folder.Sections = path, in.Enabled, in.OutputMode, outputDir, in.Profile
	return folder, s.Store.SaveFolder(&folder)
}

// Finished remembers a watch job's files, so neither is converted again.
func (s Service) Finished(job store.Job) error {
	if job.FolderID == nil {
		return nil
	}
	for _, p := range []string{job.SourcePath, job.ResultPath} {
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.Store.MarkSeen(*job.FolderID, p, info.Size(), info.ModTime().UnixNano()); err != nil {
			return err
		}
	}
	return nil
}
