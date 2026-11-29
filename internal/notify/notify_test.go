// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package notify

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSuccessPayload(t *testing.T) {
	e := Event{
		Kind: KindSuccess, FilePath: "/media/Film.mkv", MediaType: "video",
		OriginalSize: 100, EncodedSize: 40, SizeSaved: 40 << 30, ProcessingTime: 4320,
	}
	if e.Title() != "Saved 40.0 GB" {
		t.Fatal(e.Title())
	}
	if !strings.Contains(e.Message(), "Film.mkv") || !strings.Contains(e.Message(), "1h 12m") {
		t.Fatal(e.Message())
	}
	body, err := WebhookBody(e, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["event"] != "success" || payload["size_saved"].(float64) != float64(40<<30) {
		t.Fatalf("%s", body)
	}
}

func TestDiscordFailureColour(t *testing.T) {
	e := Event{Kind: KindFailed, FilePath: "/media/Film.mkv", Detail: "ffmpeg failed"}
	if e.Title() != "Encode failed" {
		t.Fatal(e.Title())
	}
	body, err := DiscordBody(e, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Embeds []struct {
			Color int `json:"color"`
		} `json:"embeds"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Embeds[0].Color != 0xef4444 {
		t.Fatalf("color %x", payload.Embeds[0].Color)
	}
}

func TestSkipTitle(t *testing.T) {
	e := Event{Kind: KindSkip, Detail: "Already HEVC"}
	if e.Title() != "Encode skipped" || !strings.Contains(e.Message(), "Already HEVC") {
		t.Fatal(e.Message())
	}
}
