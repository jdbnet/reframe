// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"sync"
)

type sseMessage struct {
	event string
	data  string
}

type sseHub struct {
	mu   sync.Mutex
	subs map[chan sseMessage]struct{}
}

func newHub() *sseHub {
	return &sseHub{subs: map[chan sseMessage]struct{}{}}
}

func (h *sseHub) subscribe() (chan sseMessage, func()) {
	ch := make(chan sseMessage, 16)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *sseHub) broadcast(event string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := sseMessage{event: event, data: string(b)}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
		}
	}
}
