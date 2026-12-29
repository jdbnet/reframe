// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package runner converts one file.
package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/files"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/output"
	"github.com/jdbnet/reframe/internal/store"
)

type Runner struct {
	FFmpegPath string
	TempDir    string
	Sandbox    files.Sandbox
}

type Limits struct {
	Cores   int
	MinFree int64
}

type Result struct {
	Skipped    bool
	Detail     string
	ResultPath string
	OutputSize int64
}

func (r Runner) ffmpeg() string {
	if r.FFmpegPath == "" {
		return "ffmpeg"
	}
	return r.FFmpegPath
}

// Skip reports whether the file already matches what was asked for.
func (r Runner) Skip(path, kind string, sections model.Sections) (bool, string) {
	bin := encoder.ProbeBin(r.FFmpegPath)
	switch {
	case kind == model.KindImage && sections.Image.SkipMatching:
		skip, detail, err := image.Skip(path, sections.Image)
		return err == nil && skip, detail
	case kind == model.KindAudio && sections.Audio.SkipMatching:
		codec, bps := encoder.ProbeAudioBitrate(bin, path)
		return encoder.ShouldSkipAudio(codec, bps, sections.Audio.Codec, sections.Audio.Bitrate)
	case kind == model.KindVideo && sections.Video.SkipMatching:
		codec, height, _, _ := encoder.ProbeVideo(bin, path)
		return encoder.ShouldSkipVideo(codec, height, sections.Video.Resolution, sections.Video.VideoCodec)
	}
	return false, ""
}

// Run converts job.SourcePath. It fills in job.OriginalSize and job.Command as it goes.
func (r Runner) Run(ctx context.Context, job *store.Job, limits Limits, progress func(float64)) (Result, error) {
	sections, err := job.Sections()
	if err != nil {
		return Result{}, err
	}
	// Checked again here: a folder can have become a symlink since the job was queued.
	source, err := r.Sandbox.Check(job.SourcePath)
	if err != nil {
		return Result{}, err
	}
	dest, err := r.Sandbox.Check(job.OutputPath)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(source)
	if errors.Is(err, os.ErrNotExist) {
		return Result{}, errors.New("source file no longer exists")
	}
	if err != nil {
		return Result{}, err
	}
	job.OriginalSize = info.Size()
	if !job.Force {
		if skip, detail := r.Skip(source, job.Kind, sections); skip {
			return Result{Skipped: true, Detail: detail}, nil
		}
	}

	if err := os.MkdirAll(r.TempDir, 0o700); err != nil {
		return Result{}, err
	}
	if err := guardSpace(r.TempDir, filepath.Dir(dest), info.Size(), limits.MinFree); err != nil {
		return Result{}, err
	}
	work, err := os.MkdirTemp(r.TempDir, "job-*")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(work)
	// Work on a local copy, so a network share is read once.
	tempIn := filepath.Join(work, "in"+filepath.Ext(source))
	if err := copyCtx(ctx, source, tempIn); err != nil {
		return Result{}, err
	}
	ext := filepath.Ext(dest)
	if ext == "" {
		ext = filepath.Ext(source)
	}
	tempOut := filepath.Join(work, "out"+ext)

	var note string
	switch job.Kind {
	case model.KindImage:
		note, err = image.Apply(tempIn, tempOut, sections.Image)
	case model.KindAudio:
		a := sections.Audio
		err = r.encode(ctx, job, tempIn, encoder.BuildAudioArgs(tempIn, tempOut, encoder.AudioEncodeOptions{
			Codec: a.Codec, Bitrate: a.Bitrate, Container: a.Container, CustomFlags: a.CustomFlags, Threads: limits.Cores,
		}), limits.Cores, progress)
	case model.KindVideo:
		_, _, w, h := encoder.ProbeVideo(encoder.ProbeBin(r.FFmpegPath), tempIn)
		err = r.encode(ctx, job, tempIn, encoder.BuildVideoArgs(tempIn, tempOut, VideoOptions(sections.Video, w, h, limits.Cores)), limits.Cores, progress)
	default:
		err = errors.New("unsupported file")
	}
	if err != nil {
		return Result{}, err
	}

	out, err := os.Stat(tempOut)
	if err != nil {
		return Result{}, err
	}
	keepLarger := (job.Kind == model.KindVideo && sections.Video.KeepOriginalIfLarger) ||
		(job.Kind == model.KindAudio && sections.Audio.KeepOriginalIfLarger)
	if keepLarger && out.Size() >= info.Size() {
		return Result{Skipped: true, Detail: "Encoded file is not smaller, original kept", OutputSize: out.Size()}, nil
	}
	if job.Kind != model.KindImage {
		bin := encoder.ProbeBin(r.FFmpegPath)
		if err := encoder.Validate(bin, tempOut); err != nil {
			return Result{}, fmt.Errorf("output failed validation: %w", err)
		}
		in, got := encoder.ProbeDuration(bin, tempIn), encoder.ProbeDuration(bin, tempOut)
		if in > 0 && math.Abs(in-got) > 5 {
			return Result{}, fmt.Errorf("output is %.1fs long but the source is %.1fs", got, in)
		}
	}
	if job.OutputMode == model.ModeOverwrite {
		now, err := os.Stat(source)
		if err != nil || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
			return Result{}, errors.New("source file changed while it was being converted, so it was not replaced")
		}
	}
	final, err := output.Publish(tempOut, dest, source, job.OutputMode)
	if err != nil {
		return Result{}, err
	}
	return Result{ResultPath: final, OutputSize: out.Size(), Detail: note}, nil
}

// VideoOptions maps a saved section to the ffmpeg argument builder.
func VideoOptions(v model.VideoSection, width, height, threads int) encoder.VideoEncodeOptions {
	return encoder.VideoEncodeOptions{
		TargetResolution: v.Resolution, VideoCodec: v.VideoCodec, AudioCodec: v.AudioCodec,
		CRF: v.CRF, Preset: v.Preset, Tune: v.Tune, Profile: v.Profile,
		Container: v.Container, CustomFlags: v.CustomFlags, KeepExtraStreams: v.KeepExtraStreams,
		OriginalWidth: width, OriginalHeight: height, Threads: threads,
	}
}

func (r Runner) encode(ctx context.Context, job *store.Job, input string, args []string, cores int, progress func(float64)) error {
	duration := encoder.ProbeDuration(encoder.ProbeBin(r.FFmpegPath), input)
	cmd := exec.CommandContext(ctx, r.ffmpeg(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Ask the whole group to stop, then kill it if it will not.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	job.Command = quote(append([]string{r.ffmpeg()}, args...))
	slog.Info("running ffmpeg", "job", job.ID, "command", job.Command)
	if err := startOnCores(cmd, cores); err != nil {
		return err
	}
	var tail []string
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	sc.Split(scanCRLF)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if pct, ok := encoder.ParseProgress(line, duration); ok {
			progress(pct)
			continue
		}
		if strings.HasPrefix(line, "frame=") || strings.HasPrefix(line, "size=") {
			continue
		}
		slog.Info("ffmpeg: "+line, "job", job.ID)
		if tail = append(tail, line); len(tail) > 3 {
			tail = tail[1:]
		}
	}
	// Drain whatever a very long line left behind, so ffmpeg cannot block on a full pipe.
	_, _ = io.Copy(io.Discard, stderr)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.Join(tail, " / "))
	}
	return nil
}

func quote(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"'\\$`|&;<>(){}*?[]#~") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}

func scanCRLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func copyCtx(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, ctxReader{ctx, in})
	return errors.Join(err, out.Close())
}
