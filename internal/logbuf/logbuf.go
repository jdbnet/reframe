// Package logbuf keeps the recent log lines for the Logs page.
package logbuf

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
)

const capacity = 2000

type Entry struct {
	ID      int64  `json:"id"`
	Time    int64  `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type Buffer struct {
	mu      sync.Mutex
	entries []Entry
	next    int64
	// OnEntry is called for each new line. It must not log.
	OnEntry func(Entry)
}

// Handler records everything that also goes to inner.
func (b *Buffer) Handler(inner slog.Handler) slog.Handler { return handler{b: b, inner: inner} }

func (b *Buffer) Entries() []Entry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Entry{}, b.entries...)
}

func (b *Buffer) add(e Entry) {
	b.mu.Lock()
	b.next++
	e.ID = b.next
	b.entries = append(b.entries, e)
	if len(b.entries) > capacity {
		b.entries = b.entries[len(b.entries)-capacity:]
	}
	notify := b.OnEntry
	b.mu.Unlock()
	if notify != nil {
		notify(e)
	}
}

type handler struct {
	b     *Buffer
	inner slog.Handler
	attrs []slog.Attr
}

func (h handler) Enabled(ctx context.Context, l slog.Level) bool { return h.inner.Enabled(ctx, l) }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	var text strings.Builder
	text.WriteString(r.Message)
	add := func(a slog.Attr) bool {
		fmt.Fprintf(&text, " %s=%s", a.Key, a.Value)
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(add)
	h.b.add(Entry{Time: r.Time.UnixMilli(), Level: strings.ToLower(r.Level.String()), Message: text.String()})
	return h.inner.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{b: h.b, inner: h.inner.WithAttrs(attrs), attrs: append(append([]slog.Attr{}, h.attrs...), attrs...)}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{b: h.b, inner: h.inner.WithGroup(name), attrs: h.attrs}
}
