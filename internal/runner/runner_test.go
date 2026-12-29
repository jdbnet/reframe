// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
)

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-nostdin", "-loglevel", "error", "-y"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
}

func convert(t *testing.T, source, kind string, sections model.Sections) (encoder.Media, Result) {
	t.Helper()
	dir := t.TempDir()
	job, err := jobs.Build(source, filepath.Dir(source), model.ModeDirectory, dir, kind, sections, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	r := Runner{TempDir: t.TempDir(), Sandbox: files.Sandbox{Unrestricted: true}}
	res, err := r.Run(context.Background(), &job, Limits{}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped {
		return encoder.Media{}, res
	}
	m, err := encoder.Probe("ffprobe", res.ResultPath)
	if err != nil {
		t.Fatal(err)
	}
	return m, res
}

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
}

func video(resolution string) model.Sections {
	return model.Sections{Video: model.VideoSection{
		Enabled: true, VideoCodec: "libx264", Resolution: resolution, CRF: "30", Preset: "ultrafast",
		AudioCodec: "copy", Container: "mkv", KeepExtraStreams: true, SkipMatching: true,
	}}
}

func TestMP4SubtitlesConvertToMKV(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	srt := filepath.Join(dir, "s.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "in.mp4")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc=s=320x240:d=2", "-i", srt, "-c:v", "libx264", "-c:s", "mov_text", "-metadata:s:s:0", "language=eng", src)
	s := video("")
	s.Video.SkipMatching = false // the source is already H.264
	m, _ := convert(t, src, model.KindVideo, s)
	if _, ok := m.First("subtitle"); !ok {
		t.Error("subtitle track was lost")
	}
}

func TestPortraitIsNotShrunkByA1080pCap(t *testing.T) {
	needFFmpeg(t)
	src := filepath.Join(t.TempDir(), "in.mkv")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc=s=1080x1920:d=1:r=5", "-c:v", "libx264", "-preset", "ultrafast", src)
	s := video("1080p")
	s.Video.SkipMatching = false
	m, _ := convert(t, src, model.KindVideo, s)
	if p, _ := m.Video(); p.Width != 1080 || p.Height != 1920 {
		t.Errorf("size = %dx%d", p.Width, p.Height)
	}
}

func TestTrimAndCropBars(t *testing.T) {
	needFFmpeg(t)
	src := filepath.Join(t.TempDir(), "in.mkv")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc=s=640x272:d=12:r=10", "-vf", "pad=640:360:0:44:black", "-c:v", "libx264", "-preset", "ultrafast", src)
	s := video("")
	s.Video.CropBars, s.Video.TrimStart, s.Video.TrimEnd = true, "0:02", "0:05"
	m, _ := convert(t, src, model.KindVideo, s)
	if p, _ := m.Video(); p.Height < 270 || p.Height > 276 {
		t.Errorf("height after cropping = %d", p.Height)
	}
	if m.Duration < 2.5 || m.Duration > 3.6 {
		t.Errorf("duration = %v", m.Duration)
	}
}

func TestAudioKeepsCoverArt(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	cover, src := filepath.Join(dir, "c.jpg"), filepath.Join(dir, "in.mp3")
	ffmpeg(t, "-f", "lavfi", "-i", "color=red:s=64x64", "-frames:v", "1", cover)
	ffmpeg(t, "-f", "lavfi", "-i", "sine=d=2", "-i", cover, "-map", "0", "-map", "1", "-c:v", "copy", "-disposition:v", "attached_pic", "-metadata", "title=Song", src)
	for _, c := range []struct{ codec, container string }{{"aac", "m4a"}, {"flac", "flac"}, {"libopus", "opus"}, {"libvorbis", "ogg"}} {
		t.Run(c.container, func(t *testing.T) {
			m, _ := convert(t, src, model.KindAudio, model.Sections{Audio: model.AudioSection{Enabled: true, Codec: c.codec, Container: c.container}})
			if _, ok := m.Cover(); !ok {
				t.Error("cover art was lost")
			}
			title := m.Tags["title"]
			if track, _ := m.First("audio"); title == "" {
				title = track.Title
			}
			if title != "Song" {
				t.Errorf("title = %q", title)
			}
		})
	}
}

// Settings saved by older builds could carry raw ffmpeg flags; they must have no effect.
func TestUnknownSettingsNeverReachFFmpeg(t *testing.T) {
	var s model.Sections
	if err := json.Unmarshal([]byte(`{"video":{"enabled":true,"customFlags":"-attach /etc/hostname"}}`), &s); err != nil {
		t.Fatal(err)
	}
	p, err := encoder.Video("in", "out", encoder.Media{Streams: []encoder.Stream{{Type: "video", Width: 2, Height: 2}}}, VideoOptions(s.Video, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Args {
		if a == "-attach" {
			t.Fatal("unknown setting reached ffmpeg")
		}
	}
}

func TestTargetQualityPicksACRF(t *testing.T) {
	needFFmpeg(t)
	src := filepath.Join(t.TempDir(), "in.mkv")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc2=s=640x360:d=4:r=25", "-c:v", "libx264", "-qp", "0", "-preset", "ultrafast", src)
	s := video("")
	s.Video.SkipMatching, s.Video.TargetQuality = false, 93
	_, res := convert(t, src, model.KindVideo, s)
	if !strings.Contains(res.Detail, "chosen (") {
		t.Errorf("detail = %q", res.Detail)
	}
	t.Log(res.Detail)
}

// Copied sound used to start at an earlier keyframe than the picture.
func TestTrimWithCopiedAudio(t *testing.T) {
	needFFmpeg(t)
	src := filepath.Join(t.TempDir(), "in.mp4")
	ffmpeg(t, "-f", "lavfi", "-i", "testsrc=s=320x240:d=90:r=10", "-f", "lavfi", "-i", "sine=d=90",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "250", "-c:a", "aac", src)
	for _, codec := range []string{"libx264", "copy"} {
		s := video("")
		s.Video.VideoCodec, s.Video.SkipMatching, s.Video.TrimStart, s.Video.TrimEnd = codec, false, "0:45", "1:05"
		if codec == "copy" {
			s.Video.Preset, s.Video.CRF = "", ""
		}
		m, _ := convert(t, src, model.KindVideo, s)
		// Copied video can only be cut at a keyframe.
		limit := 21.0
		if codec == "copy" {
			limit = 46
		}
		if m.Duration < 19.5 || m.Duration > limit {
			t.Errorf("%s: duration = %v", codec, m.Duration)
		}
	}
}
