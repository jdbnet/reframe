package encoder

import (
	"slices"
	"strings"
	"testing"
)

func TestScaleToCapsEitherWayUp(t *testing.T) {
	cases := []struct {
		w, h   int
		res    string
		ww, wh int
		ok     bool
	}{
		{1920, 1080, "1080p", 1920, 1080, false},
		{1080, 1920, "1080p", 1080, 1920, false},
		{2160, 3840, "1080p", 1080, 1920, true},
		{3840, 1600, "1080p", 1920, 800, true},
		{3840, 2160, "720p", 1280, 720, true},
		{640, 480, "", 640, 480, false},
	}
	for _, c := range cases {
		w, h, ok := ScaleTo(c.w, c.h, c.res)
		if w != c.ww || h != c.wh || ok != c.ok {
			t.Errorf("ScaleTo(%d, %d, %q) = %d, %d, %v", c.w, c.h, c.res, w, h, ok)
		}
	}
}

func sample() Media {
	return Media{Duration: 60, Streams: []Stream{
		{Index: 0, Type: "video", Codec: "h264", Width: 1920, Height: 1080, PixFmt: "yuv420p"},
		{Index: 1, Type: "audio", Codec: "pcm_s16le", Language: "eng"},
		{Index: 2, Type: "audio", Codec: "aac", Language: "fre"},
		{Index: 3, Type: "subtitle", Codec: "mov_text", Language: "eng"},
		{Index: 4, Type: "subtitle", Codec: "hdmv_pgs_subtitle", Language: "fre"},
	}}
}

func joined(t *testing.T, o VideoOptions) string {
	t.Helper()
	p, err := Video("in.mp4", "out", sample(), o)
	if err != nil {
		t.Fatal(err)
	}
	return " " + strings.Join(p.Args, " ") + " "
}

func TestVideoStreams(t *testing.T) {
	mkv := joined(t, VideoOptions{KeepExtraStreams: true})
	for _, want := range []string{" -c:s:0 srt ", " -c:s:1 copy ", " -c:a:0 copy ", " -map 0:2 "} {
		if !strings.Contains(mkv, want) {
			t.Errorf("mkv missing %q in%s", want, mkv)
		}
	}
	mp4 := joined(t, VideoOptions{Container: "mp4", KeepExtraStreams: true, AudioLanguages: "eng"})
	for _, want := range []string{" -c:a:0 aac ", " -c:s:0 mov_text "} {
		if !strings.Contains(mp4, want) {
			t.Errorf("mp4 missing %q in%s", want, mp4)
		}
	}
	for _, unwanted := range []string{" -map 0:2 ", " -map 0:4 "} {
		if strings.Contains(mp4, unwanted) {
			t.Errorf("mp4 has %q in%s", unwanted, mp4)
		}
	}
}

func TestInputsAreRestricted(t *testing.T) {
	p, _ := Video("in.mp4", "out.mkv", sample(), VideoOptions{})
	i := slices.Index(p.Args, "-format_whitelist")
	if i < 0 || i > slices.Index(p.Args, "-i") || strings.Contains(p.Args[i+1], "concat") || strings.Contains(p.Args[i+1], "hls") {
		t.Fatalf("input is not restricted: %v", p.Args)
	}
}

func TestShouldSkipVideo(t *testing.T) {
	cases := []struct {
		codec       string
		h           int
		res, target string
		skip        bool
	}{
		{"hevc", 1080, "", "libx265", true},
		{"h264", 1080, "", "libx265", false},
		{"hevc", 1080, "720p", "libx265", false},
		{"hevc", 720, "1080p", "libx265", true},
		{"hevc", 1080, "", "copy", false},
		{"h264", 1080, "", "libx264", true},
		{"av1", 2160, "1080p", "libsvtav1", false},
	}
	for _, c := range cases {
		skip, _ := ShouldSkipVideo(Stream{Codec: c.codec, Width: c.h * 16 / 9, Height: c.h}, c.res, c.target)
		if skip != c.skip {
			t.Errorf("%s %d vs %s %s: skip=%v", c.codec, c.h, c.target, c.res, skip)
		}
	}
}

func TestShouldSkipAudio(t *testing.T) {
	cases := []struct {
		codec   string
		bps     int
		to, br  string
		skipped bool
	}{
		{"mp3", 320000, "libmp3lame", "320k", true},
		{"mp3", 128000, "libmp3lame", "320k", false},
		{"flac", 0, "flac", "", true},
		{"aac", 192000, "libmp3lame", "320k", false},
		{"mp3", 320000, "copy", "", false},
	}
	for _, c := range cases {
		if skip, _ := ShouldSkipAudio(c.codec, c.bps, c.to, c.br); skip != c.skipped {
			t.Errorf("%+v: skip=%v", c, skip)
		}
	}
}
