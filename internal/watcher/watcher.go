// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package watcher queues files that appear in watch folders, once they have stopped changing.
package watcher

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/store"
)

// Settle is how long a file must be unchanged before it is queued.
const Settle = 2 * time.Minute

type candidate struct {
	size  int64
	mtime time.Time
	since time.Time
}

type Manager struct {
	Jobs   jobs.Service
	Runner runner.Runner
	// Queued is called after something was added.
	Queued func()
	Settle time.Duration

	mu         sync.Mutex // guards candidates and serialises ingest
	candidates map[string]candidate
	// ignored holds files no enabled type matched, so they are not probed again every minute.
	ignored map[string]candidate
	watcher *fsnotify.Watcher
	reload  chan struct{}
	stop    chan struct{}
	done    chan struct{}
	scans   sync.WaitGroup
}

func New(j jobs.Service, r runner.Runner, queued func()) (*Manager, error) {
	w, err := fsnotify.NewBufferedWatcher(4096)
	if err != nil {
		return nil, err
	}
	return &Manager{
		Jobs: j, Runner: r, Queued: queued, Settle: Settle, candidates: map[string]candidate{}, ignored: map[string]candidate{},
		watcher: w, reload: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}, nil
}

func (m *Manager) Start() {
	go func() {
		defer close(m.done)
		check := time.NewTicker(5 * time.Second)
		defer check.Stop()
		// Rescanning catches what the kernel does not report, such as changes on a network share.
		rescan := time.NewTicker(time.Minute)
		defer rescan.Stop()
		m.rescan()
		for {
			select {
			case <-m.stop:
				return
			case <-m.reload:
				m.mu.Lock()
				clear(m.ignored)
				m.mu.Unlock()
				m.rescan()
			case <-rescan.C:
				m.rescan()
			case <-check.C:
				m.Check(time.Now())
			case event, ok := <-m.watcher.Events:
				if !ok {
					return
				}
				m.event(event)
			case err, ok := <-m.watcher.Errors:
				if !ok {
					return
				}
				slog.Warn("watching folders", "err", err)
			}
		}
	}()
}

func (m *Manager) Stop() {
	close(m.stop)
	<-m.done
	m.scans.Wait()
	_ = m.watcher.Close()
}

// Reload rescans after the folders have changed.
func (m *Manager) Reload() {
	select {
	case m.reload <- struct{}{}:
	default:
	}
}

func (m *Manager) event(e fsnotify.Event) {
	if !e.Has(fsnotify.Create) && !e.Has(fsnotify.Write) && !e.Has(fsnotify.Rename) {
		return
	}
	info, err := os.Stat(e.Name)
	if err != nil || strings.HasPrefix(filepath.Base(e.Name), ".") {
		return
	}
	if info.IsDir() {
		folders := m.folders()
		m.walk(e.Name, func(path string, info fs.FileInfo) { m.note(folders, path, info) })
		return
	}
	m.note(m.folders(), e.Name, info)
}

// walk visits the files under root, watching each directory on the way.
func (m *Manager) walk(root string, visit func(string, fs.FileInfo)) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			_ = m.watcher.Add(path)
			return nil
		}
		if classify.IgnoredName(path) {
			return nil
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			visit(path, info)
		}
		return nil
	})
}

func (m *Manager) folders() []store.Folder {
	folders, err := m.Jobs.Store.Folders()
	if err != nil {
		slog.Error("reading watch folders", "err", err)
	}
	return folders
}

func (m *Manager) rescan() {
	folders := m.folders()
	for _, f := range folders {
		if f.Enabled {
			m.walk(f.Path, func(path string, info fs.FileInfo) { m.note(folders, path, info) })
		}
	}
}

// folderFor picks the deepest watch folder containing path.
func folderFor(folders []store.Folder, path string) (best store.Folder, ok bool) {
	for _, f := range folders {
		if files.Within(f.Path, path) && len(f.Path) > len(best.Path) {
			best, ok = f, true
		}
	}
	return best, ok
}

// wanted reports the folder that should convert this file now, if any.
func (m *Manager) wanted(folders []store.Folder, path string, info fs.FileInfo, force bool) (store.Folder, bool) {
	if classify.IgnoredName(path) {
		return store.Folder{}, false
	}
	f, ok := folderFor(folders, path)
	if !ok || !f.Enabled {
		return f, false
	}
	// An output folder inside the watched one is never picked up.
	if f.OutputDir != "" && f.OutputDir != f.Path && files.Within(f.Path, f.OutputDir) && files.Within(f.OutputDir, path) {
		return f, false
	}
	if _, err := m.Jobs.Sandbox.Check(path); err != nil {
		return f, false
	}
	if !force {
		if seen, err := m.Jobs.Store.Seen(f.ID, path, info.Size(), info.ModTime().UnixNano()); err != nil || seen {
			return f, false
		}
	}
	if active, err := m.Jobs.Store.HasActive(path); err != nil || active {
		return f, false
	}
	return f, true
}

// note starts, or restarts, the clock on a file.
func (m *Manager) note(folders []store.Folder, path string, info fs.FileInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, known := m.candidates[path]
	if known && c.size == info.Size() && c.mtime.Equal(info.ModTime()) {
		return
	}
	if !known {
		if i, ok := m.ignored[path]; ok && i.size == info.Size() && i.mtime.Equal(info.ModTime()) {
			return
		}
		if _, ok := m.wanted(folders, path, info, false); !ok {
			return
		}
	}
	m.candidates[path] = candidate{info.Size(), info.ModTime(), time.Now()}
}

// Check queues every candidate that has been still for long enough.
func (m *Manager) Check(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	added := false
	for path, c := range m.candidates {
		info, err := os.Stat(path)
		switch {
		case err != nil || info.IsDir():
			delete(m.candidates, path)
		case info.Size() != c.size || !info.ModTime().Equal(c.mtime):
			m.candidates[path] = candidate{info.Size(), info.ModTime(), now}
		case now.Sub(c.since) >= m.Settle:
			delete(m.candidates, path)
			added = m.ingest(path, info, false) || added
		}
	}
	if added {
		m.Queued()
	}
}

// ingest queues one settled file. The caller holds mu.
func (m *Manager) ingest(path string, info fs.FileInfo, force bool) bool {
	f, ok := m.wanted(m.folders(), path, info, force)
	if !ok {
		return false
	}
	kind := classify.Kind(path, encoder.ProbeBin(m.Runner.FFmpegPath))
	mtime := info.ModTime().UnixNano()
	remember := func() {
		if err := m.Jobs.Store.MarkSeen(f.ID, path, info.Size(), mtime); err != nil {
			slog.Error("remembering file", "file", path, "err", err)
		}
	}
	if kind == "" || !f.Sections.SectionEnabled(kind) {
		m.ignored[path] = candidate{size: info.Size(), mtime: info.ModTime()}
		return false
	}
	job, err := jobs.Build(path, f.Path, f.OutputMode, f.OutputDir, kind, f.Sections, &f.ID, force)
	if err != nil {
		slog.Warn("watch folder", "file", path, "err", err)
		return false
	}
	// Skips found here go straight to history, so scanning a library does not send a notification
	// for every file that was already fine.
	if !force {
		if skip, detail := m.Runner.Skip(path, kind, f.Sections); skip {
			job.Status, job.Detail, job.FinishedAt = model.StatusSkipped, detail, store.Now()
		}
	}
	if err := m.Jobs.Store.CreateJob(&job); err != nil {
		slog.Error("watch folder", "file", path, "err", err)
		return false
	}
	remember()
	return true
}

// ScanSoon looks through a folder in the background, so a new one does not wait for files that
// have not changed in a long while.
func (m *Manager) ScanSoon(id int64) {
	m.scans.Add(1)
	go func() {
		defer m.scans.Done()
		if _, _, err := m.Scan(id, false); err != nil {
			slog.Warn("scanning a new watch folder", "err", err)
		}
	}()
}

// Baseline remembers what a new folder already holds, so only later arrivals are converted.
func (m *Manager) Baseline(folder store.Folder) error {
	found := map[string]fs.FileInfo{}
	m.walk(folder.Path, func(path string, info fs.FileInfo) { found[path] = info })
	// Held throughout, so nothing here is queued while it is being remembered.
	m.mu.Lock()
	defer m.mu.Unlock()
	for path, info := range found {
		if err := m.Jobs.Store.MarkSeen(folder.ID, path, info.Size(), info.ModTime().UnixNano()); err != nil {
			return err
		}
		delete(m.candidates, path)
	}
	return nil
}

// Scan looks through one folder now. Files still being written are queued once they settle.
// With force, everything is converted again, including what was done before.
func (m *Manager) Scan(id int64, force bool) (queued, waiting int, err error) {
	folder, err := m.Jobs.Store.Folder(id)
	if err != nil {
		return 0, 0, err
	}
	type file struct {
		path string
		info fs.FileInfo
	}
	var found []file
	m.walk(folder.Path, func(path string, info fs.FileInfo) { found = append(found, file{path, info}) })
	folders := m.folders()
	for _, f := range found {
		if time.Since(f.info.ModTime()) < m.Settle {
			m.note(folders, f.path, f.info)
			waiting++
			continue
		}
		m.mu.Lock()
		delete(m.candidates, f.path)
		if m.ingest(f.path, f.info, force) {
			queued++
		}
		m.mu.Unlock()
	}
	if queued > 0 {
		m.Queued()
	}
	return queued, waiting, nil
}
