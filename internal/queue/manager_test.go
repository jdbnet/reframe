// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package queue

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/model"
)

type scripted struct {
	fail map[string]bool
	ran  []string
}

func (s *scripted) Run(_ context.Context, job *db.Job, _ func(float64)) (Result, error) {
	s.ran = append(s.ran, job.SourcePath)
	if s.fail[job.SourcePath] {
		return Result{}, errors.New("boom")
	}
	return Result{OutputSize: 3}, nil
}

func TestQueueContinuesAfterFailure(t *testing.T) {
	dir := t.TempDir()
	gdb, err := db.OpenSQLite(filepath.Join(dir, "reframe.db"))
	if err != nil {
		t.Fatal(err)
	}
	runner := &scripted{fail: map[string]bool{"/a": true}}
	for _, path := range []string{"/a", "/b", "/c"} {
		if err := gdb.Create(&db.Job{SourcePath: path, Kind: model.KindImage, Status: model.StatusPending}).Error; err != nil {
			t.Fatal(err)
		}
	}
	m := New(gdb, runner)
	m.Drain(context.Background())
	if len(runner.ran) != 3 {
		t.Fatalf("ran %v", runner.ran)
	}
	var rows []db.Job
	if err := gdb.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows[0].Status != model.StatusFailed || rows[1].Status != model.StatusSuccess || rows[2].Status != model.StatusSuccess {
		t.Fatalf("statuses %#v", rows)
	}
}
