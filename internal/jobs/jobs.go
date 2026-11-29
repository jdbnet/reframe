// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package jobs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gorm.io/gorm"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/output"
	"github.com/jdbnet/reframe/internal/watchrule"
)

const (
	ActionIgnore  = "ignore"
	ActionEnqueue = "enqueue"
	ActionSkip    = "skip"
)

type Decision struct {
	Action string
	Kind   string
	Detail string
}

// Decide says what a watch folder should do with one path.
// recordedOutput is true when this path is already a job output for the folder.
func Decide(folder db.WatchFolder, path, kind string, sourceKnown, recordedOutput, force bool) Decision {
	path = filepath.Clean(path)
	if !folder.Enabled || classify.IgnoredName(path) {
		return Decision{Action: ActionIgnore}
	}
	if watchrule.SkipOutputTree(folder.Path, folder.OutputDir, path) || recordedOutput {
		return Decision{Action: ActionIgnore}
	}
	if kind == "" || !folder.Sections().SectionEnabled(kind) {
		return Decision{Action: ActionIgnore, Kind: kind}
	}
	if sourceKnown && !force {
		return Decision{Action: ActionIgnore, Kind: kind}
	}
	return Decision{Action: ActionEnqueue, Kind: kind}
}

func OutputExt(kind string, sections model.Sections) string {
	switch kind {
	case model.KindImage:
		if sections.Image.Format == "" {
			return ""
		}
		f, ok := image.ParseFormat(sections.Image.Format)
		if !ok {
			return ""
		}
		return f.Extension()
	case model.KindAudio:
		return encoder.AudioExtension(sections.Audio.Container, sections.Audio.Codec)
	case model.KindVideo:
		container := sections.Video.Container
		if container == "" {
			container = "mkv"
		}
		return encoder.VideoExtension(container)
	default:
		return ""
	}
}

func BuildJob(source, root, mode, outputDir, kind string, sections model.Sections, watchID *uint, force bool, priority int) (db.Job, error) {
	if mode == "" {
		mode = model.ModeDirectory
	}
	dest, err := output.Destination(source, root, outputDir, mode, OutputExt(kind, sections))
	if err != nil {
		return db.Job{}, err
	}
	info, err := os.Stat(source)
	if err != nil {
		return db.Job{}, err
	}
	job := db.Job{
		Kind: kind, SourcePath: filepath.Clean(source), OutputPath: dest,
		OutputMode: mode, Root: root, WatchFolderID: watchID,
		Status: model.StatusPending, Priority: priority, OriginalSize: info.Size(), Force: force,
	}
	if err := job.SetSections(sections); err != nil {
		return db.Job{}, err
	}
	return job, nil
}

func SaveFolder(gdb *gorm.DB, folder db.WatchFolder, confirm bool) (db.WatchFolder, error) {
	folder.Path = filepath.Clean(folder.Path)
	if folder.OutputMode == "" {
		folder.OutputMode = model.ModeDirectory
	}
	var prev db.WatchFolder
	err := gdb.Where("path = ?", folder.Path).First(&prev).Error
	exists := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return db.WatchFolder{}, err
	}
	if err := output.RequireWatchConfirm(prev.OutputMode, exists, folder.OutputMode, confirm); err != nil {
		return db.WatchFolder{}, err
	}
	if exists {
		folder.ID = prev.ID
		folder.CreatedAt = prev.CreatedAt
		if err := gdb.Save(&folder).Error; err != nil {
			return db.WatchFolder{}, err
		}
		return folder, nil
	}
	if err := gdb.Create(&folder).Error; err != nil {
		return db.WatchFolder{}, err
	}
	return folder, nil
}

// EnqueuePaths walks files and directories and queues matching kinds.
// Files that match no enabled section are ignored.
func EnqueuePaths(gdb *gorm.DB, paths []string, mode, outputDir string, sections model.Sections, confirm bool) ([]db.Job, error) {
	if err := output.RequireOneOffConfirm(mode, confirm); err != nil {
		return nil, err
	}
	if mode == "" {
		mode = model.ModeDirectory
	}
	var created []db.Job
	for _, p := range paths {
		p = filepath.Clean(p)
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			root := p
			err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || classify.IgnoredName(path) {
					return nil
				}
				kind := classify.Kind(path, false)
				if kind == "" || !sections.SectionEnabled(kind) {
					return nil
				}
				job, err := BuildJob(path, root, mode, outputDir, kind, sections, nil, false, 0)
				if err != nil {
					return err
				}
				if err := gdb.Create(&job).Error; err != nil {
					return err
				}
				created = append(created, job)
				return nil
			})
			if err != nil {
				return nil, err
			}
			continue
		}
		kind := classify.Kind(p, false)
		if kind == "" || !sections.SectionEnabled(kind) {
			continue
		}
		job, err := BuildJob(p, filepath.Dir(p), mode, outputDir, kind, sections, nil, false, 0)
		if err != nil {
			return nil, err
		}
		if err := gdb.Create(&job).Error; err != nil {
			return nil, err
		}
		created = append(created, job)
	}
	return created, nil
}

// AcceptWatchFile inserts a job or a silent skip row. It returns false when the file is ignored.
func AcceptWatchFile(gdb *gorm.DB, folder db.WatchFolder, path string, force bool, probe func(kind string) (bool, string)) (bool, error) {
	if !folder.Enabled {
		return false, fmt.Errorf("watch folder is disabled")
	}
	path = filepath.Clean(path)
	kind := classify.Kind(path, true)
	recorded, err := db.OutputKnown(gdb, folder.ID, path)
	if err != nil {
		return false, err
	}
	known, err := db.SourceKnown(gdb, folder.ID, path, !force)
	if err != nil {
		return false, err
	}
	decision := Decide(folder, path, kind, known, recorded, force)
	if decision.Action != ActionEnqueue {
		return false, nil
	}
	if !force && probe != nil {
		if skip, detail := probe(kind); skip {
			job, err := BuildJob(path, folder.Path, folder.OutputMode, folder.OutputDir, kind, folder.Sections(), &folder.ID, false, 0)
			if err != nil {
				return false, err
			}
			job.Status = model.StatusSkipped
			job.Detail = detail
			return true, gdb.Create(&job).Error
		}
	}
	job, err := BuildJob(path, folder.Path, folder.OutputMode, folder.OutputDir, kind, folder.Sections(), &folder.ID, force, 0)
	if err != nil {
		return false, err
	}
	return true, gdb.Create(&job).Error
}

func MatchingFolder(gdb *gorm.DB, path string) (db.WatchFolder, bool, error) {
	var folders []db.WatchFolder
	if err := gdb.Find(&folders).Error; err != nil {
		return db.WatchFolder{}, false, err
	}
	path = filepath.Clean(path)
	var best db.WatchFolder
	found := false
	bestLen := -1
	for _, f := range folders {
		root := filepath.Clean(f.Path)
		rel, err := filepath.Rel(root, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if len(root) > bestLen {
			best = f
			bestLen = len(root)
			found = true
		}
	}
	return best, found, nil
}
