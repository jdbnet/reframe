// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import "testing"

func TestShouldSkipVideo(t *testing.T) {
	cases := []struct {
		codec, height, res, target string
		skip                       bool
	}{
		{"hevc", "1080", "", "libx265", true},
		{"h264", "1080", "", "libx265", false},
		{"hevc", "1080", "720p", "libx265", false},
		{"hevc", "720", "1080p", "libx265", true},
		{"hevc", "1080", "", "copy", false},
		{"h264", "1080", "", "libx264", true},
		{"av1", "2160", "1080p", "libsvtav1", false},
	}
	for _, tc := range cases {
		skip, _ := ShouldSkipVideo(tc.codec, tc.height, tc.res, tc.target)
		if skip != tc.skip {
			t.Fatalf("%s %s vs %s %s: skip=%v", tc.codec, tc.height, tc.target, tc.res, skip)
		}
	}
}

func TestShouldSkipAudio(t *testing.T) {
	if skip, _ := ShouldSkipAudio("mp3", 320000, "libmp3lame", "320k"); !skip {
		t.Fatal("320k mp3 should skip")
	}
	if skip, _ := ShouldSkipAudio("mp3", 128000, "libmp3lame", "320k"); skip {
		t.Fatal("128k mp3 should not skip a 320k target")
	}
	if skip, _ := ShouldSkipAudio("flac", 0, "flac", ""); !skip {
		t.Fatal("flac should skip")
	}
	if skip, _ := ShouldSkipAudio("aac", 192000, "libmp3lame", "320k"); skip {
		t.Fatal("aac is not mp3")
	}
	if skip, _ := ShouldSkipAudio("mp3", 320000, "copy", ""); skip {
		t.Fatal("copy never skips")
	}
}

func TestBuildVideoArgsDefaults(t *testing.T) {
	args := BuildVideoArgs("in.mkv", "out.mkv", VideoEncodeOptions{KeepExtraStreams: true})
	joined := " " + join(args) + " "
	for _, want := range []string{" -c:v libx265 ", " -c:a copy ", " -preset medium ", " -crf 22 ", " -f matroska "} {
		if !contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
	if contains(joined, " -threads ") {
		t.Fatal("threads should be omitted when unset")
	}
}

func TestBuildVideoThreads(t *testing.T) {
	args := BuildVideoArgs("in.mkv", "out.mkv", VideoEncodeOptions{VideoCodec: "libx265", Threads: 4})
	joined := join(args)
	if !contains(joined, "-threads 4") || !contains(joined, "pools=4") {
		t.Fatalf("threads flags missing: %s", joined)
	}
}

func join(args []string) string {
	out := ""
	for i, a := range args {
		if i > 0 {
			out += " "
		}
		out += a
	}
	return out
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
