package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/store"
)

// lostAfter is how long a worker may be silent before its job goes back in the queue.
const lostAfter = 2 * time.Minute

// lease is a job held by another machine.
type lease struct {
	id        string
	job       store.Job
	ticket    runner.Ticket
	seen      time.Time
	receiving bool
}

// Offer is what a worker is told about a job.
type Offer struct {
	Job    store.Job
	Ticket runner.Ticket
	Lease  string
}

// preparer is the part of the runner that stays on this machine for remote jobs.
type preparer interface {
	Prepare(job *store.Job) (runner.Ticket, *runner.Result, error)
	WorkDir(t runner.Ticket, minFree int64) (string, error)
	Verify(job *store.Job, t runner.Ticket, out string) error
	Finish(job *store.Job, t runner.Ticket, out, note string) (runner.Result, error)
}

// Claim gives a worker the next job. Jobs that turn out not to need converting are dealt with
// here and passed over.
func (m *Manager) Claim(worker string, kinds []string) (Offer, bool, error) {
	runs, ok := m.Runner.(preparer)
	if !ok || len(kinds) == 0 {
		return Offer{}, false, nil
	}
	for range 50 {
		if ok, _ := m.Allowed(); !ok {
			return Offer{}, false, nil
		}
		job, ok, err := m.Store.Claim(kinds...)
		if err != nil || !ok {
			return Offer{}, false, err
		}
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			return Offer{}, false, err
		}
		// Listed before it is checked, so it can be cancelled meanwhile. Until it has a lease it
		// is marked as receiving, which keeps Cancel and reap away from it.
		a := &active{kind: job.Kind, cancel: func() {}, remote: &lease{receiving: true}}
		m.mu.Lock()
		m.running[job.ID] = a
		m.mu.Unlock()
		ticket, skipped, err := runs.Prepare(&job)
		if err == nil && skipped == nil {
			job.Detail = "On " + worker
			err = m.Store.SaveResult(job)
		}
		given := &lease{id: hex.EncodeToString(buf), job: job, ticket: ticket, seen: time.Now()}
		m.mu.Lock()
		cancelled := a.cancelled
		if !cancelled && err == nil && skipped == nil {
			a.remote = given
		}
		m.mu.Unlock()
		if cancelled {
			err = context.Canceled
		}
		if err != nil || skipped != nil {
			var res runner.Result
			if skipped != nil {
				res = *skipped
			}
			m.record(job, a, res, err)
			continue
		}
		slog.Info("job given to a worker", "job", job.ID, "worker", worker, "file", job.SourcePath)
		m.Hub.Publish("job", job)
		return Offer{Job: job, Ticket: ticket, Lease: given.id}, true, nil
	}
	return Offer{}, false, nil
}

// leased finds a job that this lease still holds, and counts as hearing from the worker.
func (m *Manager) leased(id int64, leaseID string) (*active, error) {
	a := m.running[id]
	if a == nil || a.remote == nil || leaseID == "" || a.remote.id != leaseID || a.cancelled {
		return nil, store.ErrNotFound
	}
	a.remote.seen = time.Now()
	return a, nil
}

// Held returns what a worker is converting. ErrNotFound means it should give up.
func (m *Manager) Held(id int64, leaseID string) (Offer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, err := m.leased(id, leaseID)
	if err != nil {
		return Offer{}, err
	}
	return Offer{Job: a.remote.job, Ticket: a.remote.ticket, Lease: leaseID}, nil
}

// Report notes a worker's progress.
func (m *Manager) Report(id int64, leaseID string, progress float64) error {
	if _, err := m.Held(id, leaseID); err != nil {
		return err
	}
	progress = max(0, min(progress, 100))
	m.Hub.Publish("progress", map[string]any{"id": id, "progress": progress})
	return m.Store.SetProgress(id, progress)
}

// Failed ends a job a worker could not do.
func (m *Manager) Failed(id int64, leaseID, command string, reason error) error {
	m.mu.Lock()
	a, err := m.leased(id, leaseID)
	if err == nil && a.remote.receiving {
		err = store.ErrNotFound
	}
	if err == nil {
		a.remote.receiving = true
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	job := a.remote.job
	job.Command, job.Detail = clip(command, maxCommand), ""
	m.record(job, a, runner.Result{}, errors.New(clip(reason.Error(), maxReason)))
	return nil
}

// Receive takes a worker's finished file. save writes it to the path given; it is then checked
// and published as if it had been converted here.
func (m *Manager) Receive(id int64, leaseID, note, command string, save func(path string) error) error {
	runs, ok := m.Runner.(preparer)
	if !ok {
		return store.ErrNotFound
	}
	m.mu.Lock()
	a, err := m.leased(id, leaseID)
	if err == nil && a.remote.receiving {
		err = store.ErrNotFound
	}
	if err == nil {
		a.remote.receiving = true
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	job, ticket := a.remote.job, a.remote.ticket
	job.Command, job.Detail = clip(command, maxCommand), ""
	note = clip(note, maxReason)
	work, err := runs.WorkDir(ticket, int64(m.Settings.Engine().MinFreeGB)<<30)
	if err != nil {
		m.record(job, a, runner.Result{}, err)
		return nil
	}
	defer os.RemoveAll(work)
	out := filepath.Join(work, ticket.OutputName())
	if err := save(out); err != nil {
		var tooBig *http.MaxBytesError
		m.mu.Lock()
		cancelled := a.cancelled
		if !cancelled && !errors.As(err, &tooBig) {
			// A broken connection is worth another try from the worker.
			a.remote.receiving, a.remote.seen = false, time.Now()
			m.mu.Unlock()
			return err
		}
		m.mu.Unlock()
		// Cancelled, or a file that would be refused again however often it was converted.
		m.record(job, a, runner.Result{}, errors.New("the converted file is too large to accept"))
		return err
	}
	var res runner.Result
	err = runs.Verify(&job, ticket, out)
	m.mu.Lock()
	cancelled := a.cancelled
	m.mu.Unlock()
	if cancelled {
		err = context.Canceled
	}
	if err == nil {
		res, err = runs.Finish(&job, ticket, out, note)
	}
	m.record(job, a, res, err)
	return nil
}

// reap puts jobs from workers that have gone quiet back in the queue.
func (m *Manager) reap() {
	m.mu.Lock()
	var lost []store.Job
	for id, a := range m.running {
		if a.remote != nil && !a.remote.receiving && time.Since(a.remote.seen) > lostAfter {
			lost = append(lost, a.remote.job)
			delete(m.running, id)
		}
	}
	m.mu.Unlock()
	for _, job := range lost {
		slog.Warn("worker stopped reporting, job queued again", "job", job.ID, "file", job.SourcePath)
		job.Status, job.Progress, job.StartedAt, job.FinishedAt, job.Detail = "pending", 0, 0, 0, ""
		if err := m.Store.SaveResult(job); err != nil {
			slog.Error("could not queue the job again", "job", job.ID, "err", err)
		}
		m.Hub.Publish("job", job)
	}
}

// What a worker sends is cut to fit the database, whose text columns hold 64 KB.
const (
	maxReason  = 2000
	maxCommand = 16000
)

func clip(s string, n int) string {
	return strings.ToValidUTF8(s[:min(len(s), n)], "")
}
