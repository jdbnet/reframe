// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/queue"
)

type noop struct{}

func (noop) Run(context.Context, *db.Job, func(float64)) (queue.Result, error) {
	return queue.Result{}, nil
}

func TestScanRefusesDisabledFolder(t *testing.T) {
	dir := t.TempDir()
	gdb, err := db.OpenSQLite(filepath.Join(dir, "reframe.db"))
	if err != nil {
		t.Fatal(err)
	}
	watch := filepath.Join(dir, "watch")
	if err := os.MkdirAll(watch, 0o755); err != nil {
		t.Fatal(err)
	}
	saved, err := jobs.SaveFolder(gdb, db.WatchFolder{
		Path: watch, Enabled: false, OutputMode: model.ModeDirectory,
		Image: model.ImageSection{Enabled: true, Format: "jpeg"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(gdb, queue.New(gdb, noop{}), "ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Scan(saved.ID, false); err == nil {
		t.Fatal("scan should refuse a disabled folder")
	}
}
