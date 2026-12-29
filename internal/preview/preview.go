// Package preview runs one test conversion at a time, away from the queue.
package preview

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/store"
)

// Test is what the page is told about a test conversion.
type Test struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status"` // running, done or failed
	Progress float64 `json:"progress"`
	Error    string  `json:"error"`
	// The rest is set once done.
	OriginalSize int64   `json:"originalSize"`
	Estimate     int64   `json:"estimate"`
	Seconds      float64 `json:"seconds"`
	Note         string  `json:"note"`
	HasBefore    bool    `json:"hasBefore"`
	HasAfter     bool    `json:"hasAfter"`
}

type Manager struct {
	Runner runner.Runner

	mu     sync.Mutex
	wg     sync.WaitGroup
	test   Test
	before string
	after  string
	dir    string
	cancel context.CancelFunc
}

func (m *Manager) root() string { return filepath.Join(m.Runner.TempDir, "previews") }

// Start abandons any earlier test and begins a new one. source must already have been checked.
func (m *Manager) Start(source, kind string, sections model.Sections, ext string, limits runner.Limits) (string, error) {
	m.Stop()
	if err := os.MkdirAll(m.root(), 0o700); err != nil {
		return "", err
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(m.root(), "test-*")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	defer m.mu.Unlock()
	m.test = Test{ID: hex.EncodeToString(id), Kind: kind, Status: "running"}
	m.dir, m.cancel = dir, cancel
	m.wg.Add(1)
	go func(id string) {
		defer m.wg.Done()
		defer cancel()
		sample, err := m.Runner.Sample(ctx, source, kind, sections, dir, ext, limits, func(p float64) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.test.ID == id {
				m.test.Progress = p
			}
		})
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.test.ID != id {
			return
		}
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				slog.Warn("test conversion", "file", source, "err", err)
			}
			m.test.Status, m.test.Error = "failed", err.Error()
			return
		}
		m.before, m.after = sample.Before, sample.After
		m.test.Status, m.test.Progress = "done", 100
		m.test.OriginalSize, m.test.Estimate, m.test.Seconds, m.test.Note = sample.OriginalSize, sample.Estimate, sample.Seconds, sample.Note
		m.test.HasBefore, m.test.HasAfter = sample.Before != "", sample.After != ""
	}(m.test.ID)
	return m.test.ID, nil
}

// Stop cancels the current test and removes its files.
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dir != "" {
		_ = os.RemoveAll(m.dir)
	}
	m.test, m.before, m.after, m.dir, m.cancel = Test{}, "", "", "", nil
}

// Clean removes whatever an earlier run of the app left behind.
func (m *Manager) Clean() { _ = os.RemoveAll(m.root()) }

func (m *Manager) Get(id string) (Test, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id == "" || m.test.ID != id {
		return Test{}, store.ErrNotFound
	}
	return m.test, nil
}

// File is the picture or sound for "before" or "after".
func (m *Manager) File(id, which string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	path := map[string]string{"before": m.before, "after": m.after}[which]
	if id == "" || m.test.ID != id || path == "" {
		return "", store.ErrNotFound
	}
	return path, nil
}
