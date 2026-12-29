// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

const (
	KindSuccess = "success"
	KindSkip    = "skip"
	KindFailed  = "failed"
)

type Event struct {
	Kind           string
	FilePath       string
	MediaType      string
	OriginalSize   int64
	EncodedSize    int64
	SizeSaved      int64
	ProcessingTime float64
	Detail         string
	// Headline and Body replace the usual wording, for a summary of several files.
	Headline, Body string
}

type Options struct {
	Events      []string `json:"events"`
	WebhookURL  string   `json:"webhookUrl"`
	NtfyURL     string   `json:"ntfyUrl"`
	NtfyToken   string   `json:"ntfyToken"`
	DiscordURL  string   `json:"discordUrl"`
	GotifyURL   string   `json:"gotifyUrl"`
	GotifyToken string   `json:"gotifyToken"`
}

func (o Options) Wants(kind string) bool {
	for _, e := range o.Events {
		if strings.EqualFold(strings.TrimSpace(e), kind) {
			return true
		}
	}
	return false
}

func (e Event) Title() string {
	if e.Headline != "" {
		return e.Headline
	}
	switch e.Kind {
	case KindSuccess:
		if e.SizeSaved > 0 {
			return "Saved " + FormatBytes(e.SizeSaved)
		}
		if e.SizeSaved < 0 {
			return "Grew by " + FormatBytes(-e.SizeSaved)
		}
		return "Encode succeeded"
	case KindSkip:
		return "Encode skipped"
	case KindFailed:
		return "Encode failed"
	default:
		return "Reframe"
	}
}

func (e Event) Message() string {
	if e.Body != "" {
		return e.Body
	}
	var b strings.Builder
	name := filepath.Base(e.FilePath)
	if name != "" && name != "." {
		b.WriteString(name)
		b.WriteByte('\n')
	}
	if e.FilePath != "" {
		b.WriteString(e.FilePath)
	}
	switch e.Kind {
	case KindSuccess:
		b.WriteByte('\n')
		b.WriteString(sizeLine(e.OriginalSize, e.EncodedSize, e.SizeSaved))
		if e.ProcessingTime > 0 {
			b.WriteString(" in ")
			b.WriteString(FormatDuration(e.ProcessingTime))
		}
	case KindSkip, KindFailed:
		if e.Detail != "" {
			b.WriteByte('\n')
			b.WriteString(e.Detail)
		}
	}
	return strings.TrimSpace(b.String())
}

func sizeLine(original, encoded, saved int64) string {
	from := FormatBytes(original)
	to := FormatBytes(encoded)
	switch {
	case saved > 0:
		return fmt.Sprintf("Saved %s (%s -> %s)", FormatBytes(saved), from, to)
	case saved < 0:
		return fmt.Sprintf("Grew by %s (%s -> %s)", FormatBytes(-saved), from, to)
	default:
		return fmt.Sprintf("Size unchanged (%s)", from)
	}
}

func FormatBytes(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%s%d %s", sign, n, units[i])
	}
	return fmt.Sprintf("%s%.1f %s", sign, v, units[i])
}

func FormatDuration(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec + 0.5)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

type webhookPayload struct {
	Title          string  `json:"title"`
	Message        string  `json:"message"`
	Time           string  `json:"time"`
	Event          string  `json:"event"`
	FilePath       string  `json:"file_path"`
	MediaType      string  `json:"media_type"`
	OriginalSize   int64   `json:"original_size"`
	EncodedSize    int64   `json:"encoded_size"`
	SizeSaved      int64   `json:"size_saved"`
	ProcessingTime float64 `json:"processing_time"`
	Detail         string  `json:"detail,omitempty"`
}

func WebhookBody(e Event, now time.Time) ([]byte, error) {
	return json.Marshal(webhookPayload{
		Title: e.Title(), Message: e.Message(), Time: now.Format(time.RFC3339),
		Event: e.Kind, FilePath: e.FilePath, MediaType: e.MediaType,
		OriginalSize: e.OriginalSize, EncodedSize: e.EncodedSize, SizeSaved: e.SizeSaved,
		ProcessingTime: e.ProcessingTime, Detail: e.Detail,
	})
}

func DiscordBody(e Event, now time.Time) ([]byte, error) {
	color := 0x21d198
	switch e.Kind {
	case KindSkip:
		color = 0xf59e0b
	case KindFailed:
		color = 0xef4444
	}
	return json.Marshal(map[string]any{
		"username": "Reframe",
		"embeds": []map[string]any{{
			"title": e.Title(), "description": e.Message(), "color": color,
			"timestamp": now.UTC().Format(time.RFC3339),
		}},
	})
}

// Redirects are not followed, so a token cannot be carried to another host.
var httpClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// redact drops the address, which often carries a secret, from transport errors.
func redact(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func Send(opt Options, e Event) {
	if !opt.Wants(e.Kind) {
		return
	}
	now := time.Now()
	type dest struct {
		name string
		fn   func() error
	}
	var jobs []dest
	if opt.WebhookURL != "" {
		url := opt.WebhookURL
		if isDiscord(url) {
			jobs = append(jobs, dest{"discord", func() error { return postDiscord(url, e, now) }})
		} else {
			jobs = append(jobs, dest{"webhook", func() error { return postWebhook(url, e, now) }})
		}
	}
	if opt.DiscordURL != "" {
		u := opt.DiscordURL
		jobs = append(jobs, dest{"discord", func() error { return postDiscord(u, e, now) }})
	}
	if opt.NtfyURL != "" {
		jobs = append(jobs, dest{"ntfy", func() error { return postNtfy(opt, e) }})
	}
	if opt.GotifyURL != "" {
		jobs = append(jobs, dest{"gotify", func() error { return postGotify(opt, e) }})
	}
	for _, j := range jobs {
		go func(j dest) {
			if err := j.fn(); err != nil {
				slog.Warn("notification failed", "to", j.name, "err", redact(err))
			}
		}(j)
	}
}

func isDiscord(raw string) bool {
	return strings.Contains(raw, "discord.com/api/webhooks") || strings.Contains(raw, "discordapp.com/api/webhooks")
}

func postWebhook(url string, e Event, now time.Time) error {
	body, err := WebhookBody(e, now)
	if err != nil {
		return err
	}
	return post(url, "application/json", nil, body)
}

func postDiscord(url string, e Event, now time.Time) error {
	body, err := DiscordBody(e, now)
	if err != nil {
		return err
	}
	return post(url, "application/json", nil, body)
}

func postNtfy(opt Options, e Event) error {
	tag := "white_check_mark"
	prio := "3"
	switch e.Kind {
	case KindSkip:
		tag, prio = "fast_forward", "2"
	case KindFailed:
		tag, prio = "x", "4"
	}
	h := map[string]string{"Title": e.Title(), "Tags": tag, "Priority": prio}
	if opt.NtfyToken != "" {
		h["Authorization"] = "Bearer " + opt.NtfyToken
	}
	return post(opt.NtfyURL, "text/plain", h, []byte(e.Message()))
}

func postGotify(opt Options, e Event) error {
	prio := 5
	switch e.Kind {
	case KindSkip:
		prio = 2
	case KindFailed:
		prio = 8
	}
	body, err := json.Marshal(map[string]any{"title": e.Title(), "message": e.Message(), "priority": prio})
	if err != nil {
		return err
	}
	u := strings.TrimRight(opt.GotifyURL, "/") + "/message"
	h := map[string]string{}
	if opt.GotifyToken != "" {
		h["X-Gotify-Key"] = opt.GotifyToken
	}
	return post(u, "application/json", h, body)
}

func post(rawURL, contentType string, headers map[string]string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}
