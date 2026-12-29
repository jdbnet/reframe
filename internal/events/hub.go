// Package events fans server-sent events out to open pages.
package events

import (
	"encoding/json"
	"sync"
)

type Message struct {
	Event string
	Data  []byte
}

type Hub struct {
	mu     sync.Mutex
	subs   map[chan Message]struct{}
	closed bool
}

func New() *Hub { return &Hub{subs: map[chan Message]struct{}{}} }

// Publish never blocks; a subscriber that has fallen behind misses the message.
func (h *Hub) Publish(event string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- Message{event, b}:
		default:
		}
	}
}

// Subscribe returns a channel that is closed when the hub shuts down.
func (h *Hub) Subscribe() (<-chan Message, func()) {
	ch := make(chan Message, 64)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(ch)
		return ch, func() {}
	}
	h.subs[ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, ch)
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		close(ch)
		delete(h.subs, ch)
	}
}
