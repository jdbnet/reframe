// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/store"
)

// sampleSeconds is how much of a video or track a test converts.
const sampleSeconds = 30.0

// Sample is the outcome of a test conversion. Before and After are files to show, and are
// empty when there is nothing to look at or listen to.
type Sample struct {
	Before, After string
	OriginalSize  int64
	// Estimate is what the whole file would come to.
	Estimate int64
	// Seconds is how much was converted; 0 means all of it.
	Seconds float64
	Note    string
}

// Sample converts part of a file into dir so the result can be judged before queuing it.
func (r Runner) Sample(ctx context.Context, source, kind string, sections model.Sections, dir string, ext string, limits Limits, progress func(float64)) (Sample, error) {
	info, err := os.Stat(source)
	if err != nil {
		return Sample{}, err
	}
	if err := guardSpace(dir, dir, info.Size()/4, limits.MinFree); err != nil {
		return Sample{}, err
	}
	out := Sample{OriginalSize: info.Size()}
	job := &store.Job{Kind: kind}
	converted := filepath.Join(dir, "after"+ext)

	var start, length, whole float64
	if kind != model.KindImage {
		media, err := encoder.Probe(encoder.ProbeBin(r.FFmpegPath), source)
		if err != nil {
			return Sample{}, err
		}
		cut := trim(sections.Video.TrimStart, sections.Video.TrimEnd)
		if kind == model.KindAudio {
			cut = trim(sections.Audio.TrimStart, sections.Audio.TrimEnd)
		}
		if whole, err = expectedLength(cut, media.Duration); err != nil {
			return Sample{}, err
		}
		length = min(sampleSeconds, whole)
		start = cut.Start + (whole-length)/2
		if length > 0 {
			from, to := seconds(start), seconds(start+length)
			sections.Video.TrimStart, sections.Video.TrimEnd = from, to
			sections.Audio.TrimStart, sections.Audio.TrimEnd = from, to
		}
	}

	if out.Note, err = r.Transcode(ctx, job, sections, source, converted, limits, progress); err != nil {
		return Sample{}, err
	}
	done, err := os.Stat(converted)
	if err != nil {
		return Sample{}, err
	}
	out.Estimate = done.Size()
	if length > 0 && whole > length {
		out.Estimate = int64(float64(done.Size()) * whole / length)
		out.Seconds = length
	}

	switch kind {
	case model.KindImage:
		if out.Before, err = image.Viewable(source, dir, "before"); err != nil {
			return Sample{}, err
		}
		if out.After, err = image.Viewable(converted, dir, "shown"); err != nil {
			return Sample{}, err
		}
	case model.KindAudio:
		out.After = converted
	case model.KindVideo:
		out.Before, out.After = filepath.Join(dir, "before.png"), filepath.Join(dir, "frame.png")
		if err := r.stills(ctx, source, converted, sections.Video, start+length/2, length/2, out.Before, out.After, limits.Cores); err != nil {
			return Sample{}, fmt.Errorf("taking frames to compare: %w", err)
		}
	}
	return out, nil
}

func seconds(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// stills saves the same moment from the source and the result, framed and sized alike so that
// they can be laid over each other.
func (r Runner) stills(ctx context.Context, source, converted string, v model.VideoSection, sourceAt, convertedAt float64, before, after string, cores int) error {
	bin := encoder.ProbeBin(r.FFmpegPath)
	in, err := encoder.Probe(bin, source)
	if err != nil {
		return err
	}
	got, err := encoder.Probe(bin, converted)
	if err != nil {
		return err
	}
	picture, ok := got.Video()
	if !ok {
		return errors.New("the result has no picture")
	}
	var filters []string
	if v.CropBars {
		crop, err := encoder.DetectCrop(ctx, r.ffmpeg(), source, in)
		if err != nil {
			return err
		}
		if crop != "" {
			filters = append(filters, "crop="+crop)
		}
	}
	filters = append(filters, fmt.Sprintf("scale=%d:%d", picture.Width, picture.Height))
	original, _ := in.Video()
	run := r.collect(cores)
	if _, err := run(ctx, encoder.Still(source, sourceAt, filters, original.HDR(), before)); err != nil {
		return err
	}
	_, err = run(ctx, encoder.Still(converted, convertedAt, nil, picture.HDR(), after))
	return err
}
