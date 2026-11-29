// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"

	"gorm.io/gorm"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/httpapi"
	"github.com/jdbnet/reframe/internal/notify"
	"github.com/jdbnet/reframe/internal/queue"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/watcher"
)

type Options struct {
	Mode           string
	DB             *gorm.DB
	Listen         string
	Token          string
	AuthUser       string
	AuthPass       string
	BrowseRoots    []string
	ReadOnlyEngine bool
	FFmpegPath     string
	TempDir        string
	Workers        int
	Threads        int
	MinFreeGB      int
	Notifications  notify.Options
}

type Running struct {
	URL    string
	Server *httpapi.Server
	Queue  *queue.Manager
	Watch  *watcher.Manager
	HTTP   *http.Server
}

func Start(opt Options) (*Running, error) {
	eng := loadEngine(opt)
	note := loadNotify(opt)
	minFree := int64(eng.MinFreeGB) * 1024 * 1024 * 1024
	q := queue.New(opt.DB, runner.Runner{
		FFmpegPath: eng.FFmpegPath, TempDir: eng.TempDir, Threads: eng.Threads, MinFree: minFree,
	})
	q.Workers = eng.Workers
	q.Notify = note
	q.Paused = func() bool { return db.GetSetting(opt.DB, "queue_paused", "") == "1" }
	q.Window = func() (string, string) {
		return db.GetSetting(opt.DB, "encode_window_start", ""), db.GetSetting(opt.DB, "encode_window_end", "")
	}
	w, err := watcher.New(opt.DB, q, eng.FFmpegPath)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", opt.Listen)
	if err != nil {
		return nil, err
	}
	host := ln.Addr().String()
	api := httpapi.New(&httpapi.Server{
		DB: opt.DB, Queue: q, Watch: w, Mode: opt.Mode, Token: opt.Token, ListenHost: host,
		AuthUser: opt.AuthUser, AuthPass: opt.AuthPass, BrowseRoots: opt.BrowseRoots,
		ReadOnlyEngine: opt.ReadOnlyEngine,
		Engine: func() httpapi.EngineSettings {
			return currentEngine(opt.DB, eng, opt.ReadOnlyEngine)
		},
		Notify: func() notify.Options { return currentNotify(opt.DB, note, opt.ReadOnlyEngine) },
		SaveEngine: func(e httpapi.EngineSettings, n notify.Options) error {
			if opt.ReadOnlyEngine {
				return nil
			}
			b, err := json.Marshal(e)
			if err != nil {
				return err
			}
			if err := db.SetSetting(opt.DB, "engine", string(b)); err != nil {
				return err
			}
			nb, err := json.Marshal(n)
			if err != nil {
				return err
			}
			if err := db.SetSetting(opt.DB, "notifications", string(nb)); err != nil {
				return err
			}
			q.Workers = e.Workers
			q.Notify = n
			if rr, ok := q.Runner.(runner.Runner); ok {
				rr.FFmpegPath = e.FFmpegPath
				rr.TempDir = e.TempDir
				rr.Threads = e.Threads
				rr.MinFree = int64(e.MinFreeGB) * 1024 * 1024 * 1024
				q.Runner = rr
			}
			return nil
		},
	})
	srv := &http.Server{Handler: api.Handler()}
	go func() { _ = srv.Serve(ln) }()
	q.Start()
	w.Start()
	return &Running{URL: "http://" + host, Server: api, Queue: q, Watch: w, HTTP: srv}, nil
}

func (r *Running) Close() {
	if r.Watch != nil {
		r.Watch.Stop()
	}
	if r.Queue != nil {
		r.Queue.Stop()
	}
	if r.HTTP != nil {
		_ = r.HTTP.Close()
	}
}

func loadEngine(opt Options) httpapi.EngineSettings {
	base := httpapi.EngineSettings{
		FFmpegPath: opt.FFmpegPath, TempDir: opt.TempDir, Workers: opt.Workers, Threads: opt.Threads, MinFreeGB: opt.MinFreeGB,
	}
	if opt.ReadOnlyEngine {
		return base
	}
	raw := db.GetSetting(opt.DB, "engine", "")
	if raw == "" {
		if base.Workers <= 0 {
			base.Workers = 1
		}
		if base.MinFreeGB <= 0 {
			base.MinFreeGB = 5
		}
		if base.FFmpegPath == "" {
			base.FFmpegPath = "ffmpeg"
		}
		return base
	}
	var saved httpapi.EngineSettings
	if json.Unmarshal([]byte(raw), &saved) != nil {
		return base
	}
	return saved
}

func loadNotify(opt Options) notify.Options {
	if opt.ReadOnlyEngine {
		if len(opt.Notifications.Events) == 0 {
			opt.Notifications.Events = []string{"success", "skip", "failed"}
		}
		return opt.Notifications
	}
	raw := db.GetSetting(opt.DB, "notifications", "")
	if raw == "" {
		return notify.Options{Events: []string{"success", "skip", "failed"}}
	}
	var n notify.Options
	if json.Unmarshal([]byte(raw), &n) != nil {
		return notify.Options{Events: []string{"success", "skip", "failed"}}
	}
	return n
}

func currentEngine(gdb *gorm.DB, fallback httpapi.EngineSettings, readOnly bool) httpapi.EngineSettings {
	if readOnly {
		return fallback
	}
	return loadEngine(Options{DB: gdb, FFmpegPath: fallback.FFmpegPath, TempDir: fallback.TempDir, Workers: fallback.Workers, Threads: fallback.Threads, MinFreeGB: fallback.MinFreeGB})
}

func currentNotify(gdb *gorm.DB, fallback notify.Options, readOnly bool) notify.Options {
	if readOnly {
		return fallback
	}
	return loadNotify(Options{DB: gdb, Notifications: fallback})
}

// Touch keeps the import used when formatting URLs in callers.
func FormatURL(host string) string { return fmt.Sprintf("http://%s", host) }
