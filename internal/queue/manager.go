// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package queue

import (
	"context"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/notify"
)

type Result struct {
	Skipped    bool
	Detail     string
	OutputSize int64
}

type Runner interface {
	Run(ctx context.Context, job *db.Job, progress func(float64)) (Result, error)
}

type Events interface {
	JobUpdated(job db.Job)
	Progress(id uint, progress float64)
}

type Manager struct {
	DB      *gorm.DB
	Runner  Runner
	Events  Events
	Notify  notify.Options
	Workers int
	Paused  func() bool
	Window  func() (string, string)
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	trigger chan struct{}
	mu      sync.Mutex
	running map[uint]context.CancelFunc
}

func New(gdb *gorm.DB, runner Runner) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		DB: gdb, Runner: runner, Workers: 1,
		ctx: ctx, cancel: cancel,
		trigger: make(chan struct{}, 1),
		running: map[uint]context.CancelFunc{},
	}
}

func (m *Manager) Start() {
	_ = db.MarkInterrupted(m.DB)
	n := m.Workers
	if n < 1 {
		n = 1
	}
	if n > 16 {
		n = 16
	}
	for i := 0; i < n; i++ {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			for {
				select {
				case <-m.ctx.Done():
					return
				case <-m.trigger:
					for m.ProcessOne(m.ctx) {
					}
				}
			}
		}()
	}
	m.Trigger()
}

func (m *Manager) Stop() {
	m.cancel()
	m.mu.Lock()
	for _, c := range m.running {
		c()
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) Trigger() {
	select {
	case m.trigger <- struct{}{}:
	default:
	}
}

func (m *Manager) allowed() bool {
	if m.Paused != nil && m.Paused() {
		return false
	}
	start, end := "", ""
	if m.Window != nil {
		start, end = m.Window()
	}
	return WindowOpen(start, end, time.Now())
}

// ProcessOne claims and finishes a single pending job.
// A runner error is recorded on that job and does not stop the caller from processing the next one.
// It returns false when there is nothing to run.
func (m *Manager) ProcessOne(ctx context.Context) bool {
	if !m.allowed() {
		return false
	}
	job, ok, err := db.ClaimNext(m.DB)
	if err != nil || !ok {
		return false
	}
	m.emit(*job)
	jobCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.running[job.ID] = cancel
	m.mu.Unlock()
	started := time.Now()
	res, runErr := m.Runner.Run(jobCtx, job, func(p float64) {
		_ = m.DB.Model(&db.Job{}).Where("id = ?", job.ID).Update("progress", p).Error
		if m.Events != nil {
			m.Events.Progress(job.ID, p)
		}
	})
	cancel()
	m.mu.Lock()
	delete(m.running, job.ID)
	m.mu.Unlock()

	now := time.Now()
	job.FinishedAt = &now
	elapsed := now.Sub(started).Seconds()
	switch {
	case runErr != nil:
		job.Status = model.StatusFailed
		job.Error = runErr.Error()
		m.notify(*job, notify.KindFailed, job.Error, elapsed)
	case res.Skipped:
		job.Status = model.StatusSkipped
		job.Detail = res.Detail
		job.OutputSize = res.OutputSize
		m.notify(*job, notify.KindSkip, res.Detail, elapsed)
	default:
		job.Status = model.StatusSuccess
		job.OutputSize = res.OutputSize
		job.Progress = 100
		job.Detail = res.Detail
		m.notify(*job, notify.KindSuccess, "", elapsed)
	}
	_ = m.DB.Save(job).Error
	m.emit(*job)
	m.Trigger()
	return true
}

func (m *Manager) Cancel(id uint) error {
	m.mu.Lock()
	cancel, running := m.running[id]
	m.mu.Unlock()
	if running {
		cancel()
		return nil
	}
	res := m.DB.Where("id = ? AND status = ?", id, model.StatusPending).Delete(&db.Job{})
	return res.Error
}

func (m *Manager) emit(job db.Job) {
	if m.Events != nil {
		m.Events.JobUpdated(job)
	}
}

func (m *Manager) notify(job db.Job, kind, detail string, elapsed float64) {
	saved := int64(0)
	if kind == notify.KindSuccess {
		saved = job.OriginalSize - job.OutputSize
	}
	notify.Send(m.Notify, notify.Event{
		Kind: kind, FilePath: job.SourcePath, MediaType: job.Kind,
		OriginalSize: job.OriginalSize, EncodedSize: job.OutputSize, SizeSaved: saved,
		ProcessingTime: elapsed, Detail: detail,
	})
}

// Drain processes until the queue is empty or paused. Used by tests.
func (m *Manager) Drain(ctx context.Context) {
	for m.ProcessOne(ctx) {
	}
}
