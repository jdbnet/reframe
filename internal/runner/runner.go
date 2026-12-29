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
	Hardware   *encoder.Detector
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
	if kind == model.KindImage {
		if !sections.Image.SkipMatching {
			return false, ""
		}
		skip, detail, err := image.Skip(path, sections.Image)
		return err == nil && skip, detail
	}
	if (kind == model.KindAudio && !sections.Audio.SkipMatching) || (kind == model.KindVideo && !sections.Video.SkipMatching) {
		return false, ""
	}
	m, err := encoder.Probe(encoder.ProbeBin(r.FFmpegPath), path)
	if err != nil {
		return false, ""
	}
	return skipMedia(kind, sections, m)
}

// skipMedia is Skip for a video or track that has already been probed.
func skipMedia(kind string, sections model.Sections, m encoder.Media) (bool, string) {
	switch {
	case kind == model.KindAudio && sections.Audio.SkipMatching:
		track, ok := m.First("audio")
		if !ok || audioChanges(sections.Audio, m) {
			return false, ""
		}
		return encoder.ShouldSkipAudio(track.Codec, track.BitRate, sections.Audio.Codec, sections.Audio.Bitrate)
	case kind == model.KindVideo && sections.Video.SkipMatching:
		picture, ok := m.Video()
		if !ok || videoChanges(sections.Video, m) {
			return false, ""
		}
		return encoder.ShouldSkipVideo(picture, sections.Video.Resolution, sections.Video.VideoCodec)
	}
	return false, ""
}

// Ticket is a job that has been checked and is ready to convert.
type Ticket struct {
	Source, Dest string
	Sections     model.Sections
	size         int64
	modified     time.Time
}

// Prepare checks a job's paths and whether it needs doing. A non-nil result means it does not.
func (r Runner) Prepare(job *store.Job) (Ticket, *Result, error) {
	sections, err := job.Sections()
	if err != nil {
		return Ticket{}, nil, err
	}
	// Checked again here: a folder can have become a symlink since the job was queued.
	source, err := r.Sandbox.Check(job.SourcePath)
	if err != nil {
		return Ticket{}, nil, err
	}
	dest, err := r.Sandbox.Check(job.OutputPath)
	if err != nil {
		return Ticket{}, nil, err
	}
	info, err := os.Stat(source)
	if errors.Is(err, os.ErrNotExist) {
		return Ticket{}, nil, errors.New("source file no longer exists")
	}
	if err != nil {
		return Ticket{}, nil, err
	}
	job.OriginalSize = info.Size()
	t := Ticket{Source: source, Dest: dest, Sections: sections, size: info.Size(), modified: info.ModTime()}
	if !job.Force {
		if skip, detail := r.Skip(source, job.Kind, sections); skip {
			return t, &Result{Skipped: true, Detail: detail}, nil
		}
	}
	return t, nil, nil
}

// OutputName is what the converted file should be called inside a working folder.
func (t Ticket) OutputName() string {
	ext := filepath.Ext(t.Dest)
	if ext == "" {
		ext = filepath.Ext(t.Source)
	}
	return "out" + ext
}

// WorkDir makes a folder for one job, after checking there is room for it.
func (r Runner) WorkDir(t Ticket, minFree int64) (string, error) {
	if err := os.MkdirAll(r.TempDir, 0o700); err != nil {
		return "", err
	}
	if err := guardSpace(r.TempDir, filepath.Dir(t.Dest), t.size, minFree); err != nil {
		return "", err
	}
	return os.MkdirTemp(r.TempDir, "job-*")
}

// Finish puts a converted file where it belongs.
func (r Runner) Finish(job *store.Job, t Ticket, tempOut, note string) (Result, error) {
	out, err := os.Stat(tempOut)
	if err != nil {
		return Result{}, err
	}
	keepLarger := (job.Kind == model.KindVideo && t.Sections.Video.KeepOriginalIfLarger) ||
		(job.Kind == model.KindAudio && t.Sections.Audio.KeepOriginalIfLarger)
	if keepLarger && out.Size() >= t.size {
		return Result{Skipped: true, Detail: "Encoded file is not smaller, original kept", OutputSize: out.Size()}, nil
	}
	if job.OutputMode == model.ModeOverwrite {
		now, err := os.Stat(t.Source)
		if err != nil || now.Size() != t.size || !now.ModTime().Equal(t.modified) {
			return Result{}, errors.New("source file changed while it was being converted, so it was not replaced")
		}
	}
	final, err := output.Publish(tempOut, t.Dest, t.Source, job.OutputMode)
	if err != nil {
		return Result{}, err
	}
	return Result{ResultPath: final, OutputSize: out.Size(), Detail: note}, nil
}

func (r Runner) Run(ctx context.Context, job *store.Job, limits Limits, progress func(float64)) (Result, error) {
	t, skipped, err := r.Prepare(job)
	if err != nil {
		return Result{}, err
	}
	if skipped != nil {
		return *skipped, nil
	}
	work, err := r.WorkDir(t, limits.MinFree)
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(work)
	// Work on a local copy, so a network share is read once.
	tempIn := filepath.Join(work, "in"+filepath.Ext(t.Source))
	if err := copyCtx(ctx, t.Source, tempIn); err != nil {
		return Result{}, err
	}
	tempOut := filepath.Join(work, t.OutputName())
	note, err := r.Transcode(ctx, job, t.Sections, tempIn, tempOut, limits, progress)
	if err != nil {
		return Result{}, err
	}
	return r.Finish(job, t, tempOut, note)
}

// Transcode writes the converted copy of in to out and checks it. The note says what was lost.
func (r Runner) Transcode(ctx context.Context, job *store.Job, sections model.Sections, in, out string, limits Limits, progress func(float64)) (string, error) {
	if job.Kind == model.KindImage {
		collect := r.collectAs(limits.Cores)
		return image.ApplyWith(func(name string, args []string) error {
			_, err := collect(ctx, name, args)
			return err
		}, in, out, sections.Image)
	}
	bin := encoder.ProbeBin(r.FFmpegPath)
	media, err := encoder.Probe(bin, in)
	if err != nil {
		return "", err
	}
	var plan encoder.Plan
	var cut encoder.Trim
	switch job.Kind {
	case model.KindAudio:
		opt := encoder.NormalizeAudioOptions(AudioOptions(sections.Audio, limits.Cores))
		cut = opt.Trim
		if cover, ok := media.Cover(); ok && (opt.Container == "ogg" || opt.Container == "opus") {
			meta := filepath.Join(filepath.Dir(out), "cover.txt")
			carried, err := encoder.OggCover(ctx, r.ffmpeg(), in, cover, meta)
			if err != nil {
				return "", err
			}
			if carried {
				opt.Metadata = meta
			}
		}
		plan, err = encoder.Audio(in, out, media, opt)
		if _, ok := media.Cover(); ok && opt.Metadata == "" && !encoder.CoverContainer(opt.Container) {
			plan.Notes = append(plan.Notes, "Cover art cannot be kept in this format")
		}
	case model.KindVideo:
		opt := VideoOptions(sections.Video, limits.Cores)
		cut = opt.Trim
		if sections.Video.CropBars && opt.Codec != "copy" {
			if opt.Crop, err = encoder.DetectCrop(ctx, r.ffmpeg(), in, media); err != nil {
				return "", err
			}
		}
		fallback, herr := r.useHardware(sections.Video.Hardware, &opt)
		if herr != nil {
			return "", herr
		}
		chosen := ""
		if target := sections.Video.TargetQuality; target > 0 && opt.Codec != "copy" {
			// The search takes the first third of the progress bar.
			opt.CRF, chosen, err = encoder.FindCRF(ctx, r.collect(limits.Cores), bin, in, media, opt, target, filepath.Dir(out),
				func(done float64) { progress(done * 30) })
			if err != nil {
				return "", err
			}
			whole := progress
			progress = func(p float64) { whole(30 + p*0.7) }
		}
		plan, err = encoder.Video(in, out, media, opt)
		if chosen != "" {
			plan.Notes = append(plan.Notes, chosen)
		}
		if fallback != "" {
			plan.Notes = append(plan.Notes, fallback)
		}
	default:
		err = errors.New("unsupported file")
	}
	if err != nil {
		return "", err
	}
	want, err := expectedLength(cut, media.Duration)
	if err != nil {
		return "", err
	}
	if err := r.encode(ctx, job, plan.Args, want, limits.Cores, progress); err != nil {
		return "", err
	}
	if err := r.validate(out, want); err != nil {
		return "", err
	}
	return plan.Note(), nil
}

func (r Runner) encode(ctx context.Context, job *store.Job, args []string, duration float64, cores int, progress func(float64)) error {
	cmd := command(ctx, r.ffmpeg(), args)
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

// validate checks a converted video or track is readable and about the expected length.
func (r Runner) validate(path string, want float64) error {
	got, err := encoder.Probe(encoder.ProbeBin(r.FFmpegPath), path)
	if err != nil {
		return fmt.Errorf("output failed validation: %w", err)
	}
	if want > 0 && math.Abs(want-got.Duration) > 5 {
		return fmt.Errorf("output is %.1fs long but %.1fs was expected", got.Duration, want)
	}
	return nil
}

// Verify checks a file converted elsewhere before it is put in place.
func (r Runner) Verify(job *store.Job, t Ticket, out string) error {
	if job.Kind == model.KindImage {
		if _, _, err := image.Info(out); err != nil {
			return fmt.Errorf("output failed validation: %w", err)
		}
		return nil
	}
	media, err := encoder.Probe(encoder.ProbeBin(r.FFmpegPath), t.Source)
	if err != nil {
		return err
	}
	cut := trim(t.Sections.Video.TrimStart, t.Sections.Video.TrimEnd)
	if job.Kind == model.KindAudio {
		cut = trim(t.Sections.Audio.TrimStart, t.Sections.Audio.TrimEnd)
	}
	want, err := expectedLength(cut, media.Duration)
	if err != nil {
		return err
	}
	return r.validate(out, want)
}

// collectAs runs a program to the end and returns what it printed, under the same core limit
// and cancellation as a conversion.
func (r Runner) collectAs(cores int) func(context.Context, string, []string) (string, error) {
	return func(ctx context.Context, name string, args []string) (string, error) {
		cmd := command(ctx, name, args)
		var out tailBuffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := startOnCores(cmd, cores); err != nil {
			return "", err
		}
		err := cmd.Wait()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w: %s", filepath.Base(name), err, strings.TrimSpace(string(out.last(400))))
		}
		return string(out.data), nil
	}
}

// collect is collectAs for ffmpeg.
func (r Runner) collect(cores int) encoder.Run {
	run := r.collectAs(cores)
	return func(ctx context.Context, args []string) (string, error) { return run(ctx, r.ffmpeg(), args) }
}

func command(ctx context.Context, name string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Killed outright: the output of a stopped job is thrown away, so letting ffmpeg finish
	// writing it only delays the cancel.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second
	return cmd
}

// tailBuffer keeps the end of a command's output, which is where the results are.
type tailBuffer struct{ data []byte }

func (b *tailBuffer) Write(p []byte) (int, error) {
	const limit = 64 << 10
	b.data = append(b.data, p...)
	if len(b.data) > limit {
		b.data = b.data[len(b.data)-limit:]
	}
	return len(p), nil
}

func (b *tailBuffer) last(n int) []byte { return b.data[max(0, len(b.data)-n):] }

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
