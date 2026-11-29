// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package watcher

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"gorm.io/gorm"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/queue"
)

const (
	debounceDuration = 2 * time.Minute
	stablePoll       = 5 * time.Second
	stableNeeded     = 3
	maxStableWait    = 30 * time.Minute
)

type Manager struct {
	DB       *gorm.DB
	Queue    *queue.Manager
	FFmpeg   string
	watcher  *fsnotify.Watcher
	timers   map[string]*time.Timer
	timersMu sync.Mutex
	stop     chan struct{}
	stopOnce sync.Once
	scanMu   sync.Mutex
}

func New(gdb *gorm.DB, q *queue.Manager, ffmpeg string) (*Manager, error) {
	w, err := fsnotify.NewBufferedWatcher(4096)
	if err != nil {
		return nil, err
	}
	return &Manager{DB: gdb, Queue: q, FFmpeg: ffmpeg, watcher: w, timers: map[string]*time.Timer{}, stop: make(chan struct{})}, nil
}

func (m *Manager) Start() {
	m.reload()
	go m.loop()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-m.stop:
				return
			case <-t.C:
				m.rescan()
			}
		}
	}()
}

func (m *Manager) Stop() {
	m.stopOnce.Do(func() {
		close(m.stop)
		_ = m.watcher.Close()
	})
}

func (m *Manager) Reload() { m.reload() }

func (m *Manager) reload() {
	var folders []db.WatchFolder
	if err := m.DB.Find(&folders).Error; err != nil {
		log.Printf("watch reload: %v", err)
		return
	}
	for _, f := range folders {
		if !f.Enabled {
			continue
		}
		_ = os.MkdirAll(f.Path, 0o755)
		_ = filepath.WalkDir(f.Path, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = m.watcher.Add(path)
			}
			return nil
		})
	}
}

func (m *Manager) loop() {
	for {
		select {
		case <-m.stop:
			return
		case event, ok := <-m.watcher.Events:
			if !ok {
				return
			}
			m.dispatch(event)
		case err, ok := <-m.watcher.Errors:
			if !ok {
				return
			}
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				log.Printf("watch overflow: %v", err)
			}
		}
	}
}

func (m *Manager) dispatch(event fsnotify.Event) {
	if event.Has(fsnotify.Remove) {
		return
	}
	interesting := event.Has(fsnotify.Create) || event.Has(fsnotify.Write) || event.Has(fsnotify.Rename) || event.Has(fsnotify.Chmod)
	if !interesting {
		return
	}
	info, err := os.Stat(event.Name)
	if err != nil {
		return
	}
	if info.IsDir() {
		if event.Has(fsnotify.Create) {
			_ = m.watcher.Add(event.Name)
		}
		return
	}
	if event.Has(fsnotify.Chmod) && !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) && !event.Has(fsnotify.Rename) {
		m.schedule(event.Name, false)
		return
	}
	m.schedule(event.Name, true)
}

func (m *Manager) schedule(path string, reset bool) {
	if classify.IgnoredName(path) {
		return
	}
	path = filepath.Clean(path)
	m.timersMu.Lock()
	defer m.timersMu.Unlock()
	if t, ok := m.timers[path]; ok {
		if !reset {
			return
		}
		t.Stop()
	}
	m.timers[path] = time.AfterFunc(debounceDuration, func() {
		m.timersMu.Lock()
		delete(m.timers, path)
		m.timersMu.Unlock()
		m.afterDebounce(path)
	})
}

func (m *Manager) afterDebounce(path string) {
	last := int64(-1)
	stable := 0
	deadline := time.Now().Add(maxStableWait)
	for {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(stablePoll)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return
		}
		if info.Size() == last {
			stable++
			if stable >= stableNeeded {
				break
			}
		} else {
			stable = 0
			last = info.Size()
		}
	}
	m.ingest(path, false)
}

func (m *Manager) rescan() {
	var folders []db.WatchFolder
	if err := m.DB.Where("enabled = ?", true).Find(&folders).Error; err != nil {
		return
	}
	for _, f := range folders {
		_ = filepath.WalkDir(f.Path, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || classify.IgnoredName(path) {
				return nil
			}
			m.ingest(path, false)
			return nil
		})
	}
}

// Scan walks one folder now. A disabled folder is refused.
func (m *Manager) Scan(id uint, force bool) (int, error) {
	var folder db.WatchFolder
	if err := m.DB.First(&folder, id).Error; err != nil {
		return 0, err
	}
	if !folder.Enabled {
		return 0, errors.New("watch folder is disabled")
	}
	m.scanMu.Lock()
	defer m.scanMu.Unlock()
	n := 0
	err := filepath.WalkDir(folder.Path, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || classify.IgnoredName(path) {
			return nil
		}
		if m.ingest(path, force) {
			n++
		}
		return nil
	})
	return n, err
}

func (m *Manager) ingest(path string, force bool) bool {
	folder, ok, err := jobs.MatchingFolder(m.DB, path)
	if err != nil || !ok || !folder.Enabled {
		return false
	}
	accepted, err := jobs.AcceptWatchFile(m.DB, folder, path, force, func(kind string) (bool, string) {
		return m.probe(path, kind, folder.Sections())
	})
	if err != nil {
		log.Printf("watch %s: %v", path, err)
		return false
	}
	if accepted {
		m.Queue.Trigger()
	}
	return accepted
}

func (m *Manager) probe(path, kind string, sections model.Sections) (bool, string) {
	switch kind {
	case model.KindImage:
		img, format, err := image.DecodeFile(path)
		if err != nil {
			return false, ""
		}
		b := img.Bounds()
		return image.ShouldSkip(string(format), b.Dx(), b.Dy(), image.Target{
			Format: sections.Image.Format, Width: sections.Image.Width, Height: sections.Image.Height,
			FitMode: sections.Image.FitMode, PreserveAspect: sections.Image.PreserveAspect,
		})
	case model.KindAudio:
		bin := encoder.ProbeBin(m.FFmpeg)
		codec, bps := encoder.ProbeAudioBitrate(bin, path)
		return encoder.ShouldSkipAudio(codec, bps, sections.Audio.Codec, sections.Audio.Bitrate)
	case model.KindVideo:
		bin := encoder.ProbeBin(m.FFmpeg)
		codec, height, _, _ := encoder.ProbeVideo(bin, path)
		name := sections.Video.VideoCodec
		if name == "" {
			name = "libx265"
		}
		return encoder.ShouldSkipVideo(codec, height, sections.Video.Resolution, name)
	default:
		return false, ""
	}
}
