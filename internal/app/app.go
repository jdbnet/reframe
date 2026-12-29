// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package app wires the parts together for both the server and the desktop build.
package app

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jdbnet/reframe/internal/auth"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/database"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/events"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/logbuf"
	"github.com/jdbnet/reframe/internal/preview"
	"github.com/jdbnet/reframe/internal/queue"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/server"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
	"github.com/jdbnet/reframe/internal/watcher"
	"github.com/jdbnet/reframe/ui"
)

type App struct {
	Handler http.Handler
	close   []func()
}

// Close stops the workers, then the database.
func (a *App) Close() {
	for i := len(a.close) - 1; i >= 0; i-- {
		a.close[i]()
	}
	a.close = nil
}

// Start builds the app. desktop is nil for the server.
func Start(c config.Config, desktop *server.Desktop) (_ *App, err error) {
	logs := &logbuf.Buffer{}
	slog.SetDefault(slog.New(logs.Handler(slog.NewTextHandler(os.Stderr, nil))))
	hub := events.New()
	logs.OnEntry = func(e logbuf.Entry) { hub.Publish("log", e) }

	a := &App{}
	defer func() {
		if err != nil {
			a.Close()
		}
	}()
	db, err := database.Open(c)
	if err != nil {
		return nil, err
	}
	a.close = append(a.close, func() { _ = db.Close() })

	admin, err := auth.New(db, c.AdminUsername, c.AdminPassword, c.AuthDisabled)
	if err != nil {
		return nil, err
	}
	prefs, err := settings.Open(db, c.DataDir)
	if err != nil {
		return nil, err
	}
	sandbox, places, err := places(c)
	if err != nil {
		return nil, err
	}

	st := store.Store{DB: db}
	hardware := &encoder.Detector{FFmpeg: c.FFmpegPath}
	// Detection takes a few seconds, so get it done before anyone asks.
	go hardware.Available()
	run := runner.Runner{FFmpegPath: c.FFmpegPath, TempDir: c.TempDir, Sandbox: sandbox, Hardware: hardware}
	svc := jobs.Service{Store: st, Sandbox: sandbox}
	q := queue.New(st, run, prefs, hub)
	q.OnDone = func(j store.Job) {
		if err := svc.Finished(j); err != nil {
			slog.Error("remembering finished job", "job", j.ID, "err", err)
		}
	}
	w, err := watcher.New(svc, run, func() {
		hub.Publish("queue", nil)
		q.Trigger()
	})
	if err != nil {
		return nil, err
	}
	dist, err := fs.Sub(ui.FS, "dist")
	if err != nil {
		return nil, err
	}
	tests := &preview.Manager{Runner: run}
	tests.Clean()
	if err := q.Start(); err != nil {
		return nil, err
	}
	w.Start()
	a.close = append(a.close, q.Stop, w.Stop, hub.Close, tests.Stop)
	a.Handler = server.New(server.Deps{
		DB: db, Auth: admin, Config: c, UI: dist, Store: st, Jobs: svc, Queue: q, Watcher: w,
		Settings: prefs, Hardware: hardware, Preview: tests, Runner: run, Hub: hub, Logs: logs, Sandbox: sandbox, Places: places, Desktop: desktop,
	})
	return a, nil
}

// places sets up the folders the file browser starts from, and the sandbox around them.
func places(c config.Config) (files.Sandbox, server.Places, error) {
	s := files.Sandbox{Private: c.DataDir, Unrestricted: c.Desktop}
	var p server.Places
	if c.Desktop {
		if home, err := os.UserHomeDir(); err == nil {
			s.Roots = append(s.Roots, files.Root{Name: "Home", Path: home})
			p.Output = filepath.Join(home, "Reframe")
		}
		s.Roots = append(s.Roots, files.Root{Name: "Computer", Path: "/"})
		return s, p, nil
	}
	p.Uploads, p.Output = filepath.Join(c.DataDir, "uploads"), filepath.Join(c.DataDir, "converted")
	for _, dir := range []string{p.Uploads, p.Output} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return s, p, err
		}
	}
	// Stored as real paths, so they compare equal to the paths the sandbox hands back.
	for _, dir := range []*string{&p.Uploads, &p.Output} {
		real, err := files.Resolve(*dir)
		if err != nil {
			return s, p, err
		}
		*dir = real
	}
	for _, root := range c.MediaRoots {
		real, err := files.Resolve(root)
		if err != nil {
			slog.Warn("media folder ignored", "path", root, "err", err)
			continue
		}
		s.Roots = append(s.Roots, files.Root{Name: filepath.Base(real), Path: real})
	}
	s.Roots = append(s.Roots, files.Root{Name: "Uploads", Path: p.Uploads}, files.Root{Name: "Converted", Path: p.Output})
	return s, p, nil
}
