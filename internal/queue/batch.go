package queue

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/jdbnet/reframe/internal/notify"
)

// batchLimit keeps a queue that runs for days from saying nothing until it ends.
const batchLimit = 100

// flush sends one notification covering the jobs that have finished since the last one.
func (m *Manager) flush() {
	m.mu.Lock()
	events := m.batch
	m.batch = nil
	m.mu.Unlock()
	if len(events) == 0 {
		return
	}
	opts, err := m.Settings.Notifications()
	if err != nil {
		slog.Warn("notifications", "err", err)
		return
	}
	var wanted []notify.Event
	for _, e := range events {
		if opts.Wants(e.Kind) {
			wanted = append(wanted, e)
		}
	}
	if len(wanted) > 0 {
		notify.Send(opts, summarise(wanted))
	}
}

// summarise turns several results into one event. A single result is left as it is.
func summarise(events []notify.Event) notify.Event {
	if len(events) == 1 {
		return events[0]
	}
	var sum notify.Event
	var done, skipped int
	var failures []string
	for _, e := range events {
		sum.OriginalSize += e.OriginalSize
		sum.EncodedSize += e.EncodedSize
		sum.SizeSaved += e.SizeSaved
		sum.ProcessingTime += e.ProcessingTime
		switch e.Kind {
		case notify.KindSuccess:
			done++
		case notify.KindSkip:
			skipped++
		case notify.KindFailed:
			failures = append(failures, filepath.Base(e.FilePath)+": "+e.Detail)
		}
	}
	var lines []string
	if done > 0 {
		line := fmt.Sprintf("%d converted", done)
		if sum.SizeSaved > 0 {
			line += ", saved " + notify.FormatBytes(sum.SizeSaved)
		}
		lines = append(lines, line)
	}
	if skipped > 0 {
		lines = append(lines, fmt.Sprintf("%d skipped", skipped))
	}
	sum.Kind = notify.KindSuccess
	if done == 0 {
		sum.Kind = notify.KindSkip
	}
	if len(failures) > 0 {
		sum.Kind = notify.KindFailed
		lines = append(lines, fmt.Sprintf("%d failed", len(failures)))
		lines = append(lines, failures[:min(3, len(failures))]...)
		if len(failures) > 3 {
			lines = append(lines, fmt.Sprintf("and %d more", len(failures)-3))
		}
	}
	sum.Headline = fmt.Sprintf("Finished %d files", len(events))
	sum.Body = strings.Join(lines, "\n")
	return sum
}
