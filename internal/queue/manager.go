// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package queue runs waiting jobs.
package queue

import (
	"context"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/jdbnet/reframe/internal/events"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/notify"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
)

type Runner interface {
	Run(ctx context.Context, job *store.Job, limits runner.Limits, progress func(float64)) (runner.Result, error)
}

type Manager struct {
	Store    store.Store
	Runner   Runner
	Settings *settings.Store
	Hub      *events.Hub
	// OnDone is told about every job that finished successfully or was skipped.
	OnDone func(store.Job)

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	trigger chan struct{}

	mu      sync.Mutex
	running map[int64]*active
	batch   []notify.Event // finished, not yet notified
}

type active struct {
	kind string
	// remote is set while another machine has the job.
	remote    *lease
	cancel    context.CancelFunc
	cancelled bool // by the user, as opposed to shutting down
}

func New(st store.Store, r Runner, s *settings.Store, hub *events.Hub) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		Store: st, Runner: r, Settings: s, Hub: hub, ctx: ctx, cancel: cancel,
		trigger: make(chan struct{}, 1), running: map[int64]*active{},
	}
}

// Start requeues whatever was interrupted and begins dispatching.
func (m *Manager) Start() error {
	if err := m.Store.ResetProcessing(); err != nil {
		return err
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		// The tick picks up the encode window opening.
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			m.dispatch()
			select {
			case <-m.ctx.Done():
				return
			case <-m.trigger:
			case <-tick.C:
			}
		}
	}()
	return nil
}

func (m *Manager) Stop() {
	m.cancel()
	m.wg.Wait()
}

// Trigger looks for work now.
func (m *Manager) Trigger() {
	select {
	case m.trigger <- struct{}{}:
	default:
	}
}

// Allowed reports whether new jobs may start.
func (m *Manager) Allowed() (bool, string) {
	q := m.Settings.Queue()
	if q.Paused {
		return false, "paused"
	}
	if !WindowOpen(q.WindowStart, q.WindowEnd, time.Now()) {
		return false, "outside_window"
	}
	return true, ""
}

// room lists the kinds of file that have a free lane. Each kind has its own, so a long video
// does not hold up a folder of photos.
func (m *Manager) room() []string {
	engine := m.Settings.Engine()
	limits := map[string]int{model.KindVideo: engine.Workers, model.KindAudio: engine.AudioWorkers, model.KindImage: engine.ImageWorkers}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.running {
		if a.remote == nil {
			limits[a.kind]--
		}
	}
	var kinds []string
	for _, kind := range []string{model.KindImage, model.KindAudio, model.KindVideo} {
		if limits[kind] > 0 {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (m *Manager) dispatch() {
	m.reap()
	defer m.settle()
	for m.ctx.Err() == nil {
		if ok, _ := m.Allowed(); !ok {
			return
		}
		kinds := m.room()
		if len(kinds) == 0 {
			return
		}
		job, ok, err := m.Store.Claim(kinds...)
		if err != nil {
			slog.Error("could not take the next job", "err", err)
		}
		if err != nil || !ok {
			return
		}
		ctx, cancel := context.WithCancel(m.ctx)
		a := &active{kind: job.Kind, cancel: cancel}
		m.mu.Lock()
		m.running[job.ID] = a
		m.mu.Unlock()
		m.wg.Add(1)
		go m.run(ctx, job, a)
	}
}

// settle notifies once there is nothing left to do for now.
func (m *Manager) settle() {
	m.mu.Lock()
	due := len(m.batch) >= batchLimit || (len(m.running) == 0 && len(m.batch) > 0)
	m.mu.Unlock()
	if due && m.ctx.Err() == nil {
		m.flush()
	}
}

func (m *Manager) run(ctx context.Context, job store.Job, a *active) {
	defer m.wg.Done()
	defer a.cancel()
	m.Hub.Publish("job", job)
	slog.Info("job started", "job", job.ID, "file", job.SourcePath)
	engine := m.Settings.Engine()
	limits := runner.Limits{Cores: engine.Cores, MinFree: int64(engine.MinFreeGB) << 30}
	// Pictures are converted in this process, so Go's own parallelism is what limits them.
	if engine.Cores > 0 {
		runtime.GOMAXPROCS(min(engine.Cores, runtime.NumCPU()))
	} else {
		runtime.SetDefaultGOMAXPROCS()
	}
	var saved time.Time
	res, err := m.Runner.Run(ctx, &job, limits, func(p float64) {
		m.Hub.Publish("progress", map[string]any{"id": job.ID, "progress": p})
		if time.Since(saved) > 2*time.Second {
			saved = time.Now()
			_ = m.Store.SetProgress(job.ID, p)
		}
	})

	m.record(job, a, res, err)
}

// record saves how a job ended and frees its lane.
func (m *Manager) record(job store.Job, a *active, res runner.Result, err error) {
	m.mu.Lock()
	cancelled := a.cancelled
	m.mu.Unlock()
	var event *notify.Event
	// The lane is freed and the result recorded for the notification in one step, so the
	// dispatcher never sees an idle queue with this job missing from the batch.
	defer func() {
		m.mu.Lock()
		delete(m.running, job.ID)
		if event != nil {
			m.batch = append(m.batch, *event)
		}
		m.mu.Unlock()
		m.Trigger()
	}()

	job.FinishedAt = store.Now()
	job.ResultPath, job.OutputSize, job.Detail = res.ResultPath, res.OutputSize, res.Detail
	kind := ""
	switch {
	case err != nil && cancelled:
		job.Status = model.StatusCancelled
	case err != nil && m.ctx.Err() != nil:
		// Shutting down: run it again next time.
		job.Status, job.Progress, job.StartedAt, job.FinishedAt = model.StatusPending, 0, 0, 0
	case err != nil:
		job.Status, job.Error, kind = model.StatusFailed, err.Error(), notify.KindFailed
	case res.Skipped:
		job.Status, kind = model.StatusSkipped, notify.KindSkip
	default:
		job.Status, job.Progress, kind = model.StatusSuccess, 100, notify.KindSuccess
	}
	if err := m.Store.SaveResult(job); err != nil {
		slog.Error("could not save the result", "job", job.ID, "err", err)
	}
	slog.Info("job "+job.Status, "job", job.ID, "file", job.SourcePath, "detail", job.Detail+job.Error)
	if m.OnDone != nil && (job.Status == model.StatusSuccess || job.Status == model.StatusSkipped) {
		m.OnDone(job)
	}
	m.Hub.Publish("job", job)
	if kind != "" {
		e := eventFor(job, kind)
		event = &e
	}
}

func eventFor(job store.Job, kind string) notify.Event {
	detail := job.Detail
	if kind == notify.KindFailed {
		detail = job.Error
	}
	saved := int64(0)
	if kind == notify.KindSuccess {
		saved = job.OriginalSize - job.OutputSize
	}
	return notify.Event{
		Kind: kind, FilePath: job.SourcePath, MediaType: job.Kind,
		OriginalSize: job.OriginalSize, EncodedSize: job.OutputSize, SizeSaved: saved,
		ProcessingTime: float64(job.FinishedAt-job.StartedAt) / 1000, Detail: detail,
	}
}

// Cancel stops a running job or removes a waiting one.
func (m *Manager) Cancel(id int64) error {
	m.mu.Lock()
	a, ok := m.running[id]
	var away *lease
	if ok {
		a.cancelled = true
		a.cancel()
		// Another machine finds out when it next reports, so the job is ended here, unless a
		// request is already dealing with it.
		if a.remote != nil && !a.remote.receiving {
			away, a.remote.receiving = a.remote, true
		}
	}
	m.mu.Unlock()
	if away != nil {
		m.record(away.job, a, runner.Result{}, context.Canceled)
	}
	if ok {
		return nil
	}
	deleted, err := m.Store.DeletePending(id)
	if err == nil && !deleted {
		return store.ErrNotFound
	}
	m.Hub.Publish("queue", nil)
	return err
}
