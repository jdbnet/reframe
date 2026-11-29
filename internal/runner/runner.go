// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/output"
	"github.com/jdbnet/reframe/internal/queue"
)

type Runner struct {
	FFmpegPath string
	TempDir    string
	Threads    int
	MinFree    int64
}

func (r Runner) Run(ctx context.Context, job *db.Job, progress func(float64)) (queue.Result, error) {
	sections, err := job.Sections()
	if err != nil {
		return queue.Result{}, err
	}
	info, err := os.Stat(job.SourcePath)
	if err != nil {
		return queue.Result{}, err
	}
	job.OriginalSize = info.Size()
	outDir := filepath.Dir(job.OutputPath)
	if err := queue.GuardSpace(r.TempDir, outDir, info.Size(), r.MinFree); err != nil {
		return queue.Result{}, err
	}
	if err := os.MkdirAll(r.TempDir, 0o755); err != nil {
		return queue.Result{}, err
	}
	tempIn := filepath.Join(r.TempDir, fmt.Sprintf("in_%d_%s", job.ID, filepath.Base(job.SourcePath)))
	if err := copyCtx(ctx, job.SourcePath, tempIn); err != nil {
		return queue.Result{}, err
	}
	defer os.Remove(tempIn)

	ext := filepath.Ext(job.OutputPath)
	if ext == "" {
		ext = filepath.Ext(job.SourcePath)
	}
	tempOut := filepath.Join(r.TempDir, fmt.Sprintf("out_%d%s", job.ID, ext))
	defer os.Remove(tempOut)

	if !job.Force {
		skip, detail, probeErr := r.probeSkip(tempIn, job.Kind, sections)
		if probeErr == nil && skip {
			return queue.Result{Skipped: true, Detail: detail}, nil
		}
	}

	switch job.Kind {
	case model.KindImage:
		sec := sections.Image
		skipped, detail, err := image.Apply(tempIn, tempOut, sec)
		if err != nil {
			return queue.Result{}, err
		}
		if skipped {
			return queue.Result{Skipped: true, Detail: detail}, nil
		}
		progress(100)
	case model.KindAudio:
		if err := r.encodeAudio(ctx, tempIn, tempOut, sections.Audio, progress); err != nil {
			return queue.Result{}, err
		}
	case model.KindVideo:
		if err := r.encodeVideo(ctx, tempIn, tempOut, sections.Video, progress); err != nil {
			return queue.Result{}, err
		}
	default:
		return queue.Result{}, fmt.Errorf("unsupported file")
	}

	outInfo, err := os.Stat(tempOut)
	if err != nil {
		return queue.Result{}, err
	}
	keepLarger := false
	if job.Kind == model.KindVideo {
		keepLarger = sections.Video.KeepOriginalIfLarger
	}
	if job.Kind == model.KindAudio {
		keepLarger = sections.Audio.KeepOriginalIfLarger
	}
	if keepLarger && outInfo.Size() >= info.Size() {
		return queue.Result{Skipped: true, Detail: "Encoded file is not smaller; original kept", OutputSize: outInfo.Size()}, nil
	}
	if job.Kind != model.KindImage {
		bin := encoder.ProbeBin(r.FFmpegPath)
		srcDur := encoder.ProbeDuration(bin, tempIn)
		outDur := encoder.ProbeDuration(bin, tempOut)
		if srcDur > 0 && math.Abs(srcDur-outDur) > 5 {
			return queue.Result{}, fmt.Errorf("output duration %.1fs differs from source %.1fs", outDur, srcDur)
		}
		if err := encoder.Validate(bin, tempOut); err != nil {
			return queue.Result{}, fmt.Errorf("output failed validation: %w", err)
		}
	}
	if err := output.Publish(tempOut, job.OutputPath, job.SourcePath, job.OutputMode); err != nil {
		return queue.Result{}, err
	}
	finalSize := outInfo.Size()
	if st, err := os.Stat(job.OutputPath); err == nil {
		finalSize = st.Size()
	}
	return queue.Result{OutputSize: finalSize}, nil
}

func (r Runner) probeSkip(path, kind string, sections model.Sections) (bool, string, error) {
	switch kind {
	case model.KindImage:
		img, format, err := image.DecodeFile(path)
		if err != nil {
			return false, "", err
		}
		b := img.Bounds()
		skip, detail := image.ShouldSkip(string(format), b.Dx(), b.Dy(), image.Target{
			Format: sections.Image.Format, Width: sections.Image.Width, Height: sections.Image.Height,
			FitMode: sections.Image.FitMode, PreserveAspect: sections.Image.PreserveAspect,
		})
		return skip, detail, nil
	case model.KindAudio:
		bin := encoder.ProbeBin(r.FFmpegPath)
		codec, bps := encoder.ProbeAudioBitrate(bin, path)
		skip, detail := encoder.ShouldSkipAudio(codec, bps, sections.Audio.Codec, sections.Audio.Bitrate)
		return skip, detail, nil
	case model.KindVideo:
		bin := encoder.ProbeBin(r.FFmpegPath)
		codec, height, _, _ := encoder.ProbeVideo(bin, path)
		codecName := sections.Video.VideoCodec
		if codecName == "" {
			codecName = "libx265"
		}
		skip, detail := encoder.ShouldSkipVideo(codec, height, sections.Video.Resolution, codecName)
		return skip, detail, nil
	default:
		return false, "", nil
	}
}

func (r Runner) encodeVideo(ctx context.Context, in, out string, sec model.VideoSection, progress func(float64)) error {
	bin := encoder.ProbeBin(r.FFmpegPath)
	_, _, w, h := encoder.ProbeVideo(bin, in)
	opt := encoder.VideoEncodeOptions{
		TargetResolution: sec.Resolution, VideoCodec: sec.VideoCodec, AudioCodec: sec.AudioCodec,
		CRF: sec.CRF, Preset: sec.Preset, Tune: sec.Tune, Profile: sec.Profile,
		Container: sec.Container, CustomFlags: sec.CustomFlags,
		OriginalWidth: w, OriginalHeight: h, KeepExtraStreams: sec.KeepExtraStreams, Threads: r.Threads,
	}
	if sec.VideoCodec == "" && sec.Container == "" && sec.CustomFlags == "" {
		opt.KeepExtraStreams = true
	}
	args := encoder.BuildVideoArgs(in, out, opt)
	return r.runFFmpeg(ctx, bin, in, args, progress)
}

func (r Runner) encodeAudio(ctx context.Context, in, out string, sec model.AudioSection, progress func(float64)) error {
	opt := encoder.AudioEncodeOptions{
		Codec: sec.Codec, Bitrate: sec.Bitrate, Container: sec.Container,
		CustomFlags: sec.CustomFlags, Threads: r.Threads,
	}
	args := encoder.BuildAudioArgs(in, out, opt)
	return r.runFFmpeg(ctx, encoder.ProbeBin(r.FFmpegPath), in, args, progress)
}

func (r Runner) runFFmpeg(ctx context.Context, probeBin, input string, args []string, progress func(float64)) error {
	bin := r.FFmpegPath
	if bin == "" {
		bin = "ffmpeg"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	dur := encoder.ProbeDuration(probeBin, input)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		sc.Split(scanCRLF)
		for sc.Scan() {
			if pct, ok := encoder.ParseProgress(sc.Text(), dur); ok {
				progress(pct)
			}
		}
	}()
	waitErr := cmd.Wait()
	<-done
	if ctx.Err() != nil {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			pid := cmd.Process.Pid
			go func() {
				time.Sleep(5 * time.Second)
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}()
		}
		return ctx.Err()
	}
	if waitErr != nil {
		return fmt.Errorf("ffmpeg: %w", waitErr)
	}
	return nil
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
	defer out.Close()
	buf := make([]byte, 1024*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}
