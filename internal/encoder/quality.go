// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Run executes ffmpeg and returns what it printed. The caller decides how it is limited.
type Run func(ctx context.Context, args []string) (string, error)

var (
	vmafLine = regexp.MustCompile(`VMAF score: ([0-9.]+)`)
	ssimLine = regexp.MustCompile(`All:([0-9.]+)`)
)

// ssimFor is roughly the SSIM that looks as good as a VMAF score, for builds without libvmaf.
func ssimFor(target int) float64 {
	switch {
	case target >= 95:
		return 0.985
	case target >= 93:
		return 0.98
	default:
		return 0.97
	}
}

// crfRange is the span worth searching for each encoder.
func crfRange(codec, backend string) (int, int) {
	switch {
	case codec == "libsvtav1":
		return 18, 52
	case backend != Software:
		return 16, 40
	default:
		return 15, 34
	}
}

// samples picks the stretches of the file to judge by.
func samples(trim Trim, duration float64) []Trim {
	length := trim.Length(duration)
	if length <= 40 {
		return []Trim{{Start: trim.Start, End: trim.Start + min(length, 20)}}
	}
	var list []Trim
	for _, at := range []float64{0.2, 0.5, 0.8} {
		start := trim.Start + length*at - 3
		list = append(list, Trim{Start: start, End: start + 6})
	}
	return list
}

// FindCRF returns the highest CRF whose samples still reach the target quality, which is a
// VMAF score. The note says what was chosen. work is a folder for the sample files.
func FindCRF(ctx context.Context, run Run, probeBin, in string, m Media, o VideoOptions, target int, work string, progress func(float64)) (crf, note string, err error) {
	o = normalise(o)
	picture, ok := m.Video()
	if !ok {
		return "", "", errors.New("the file has no picture")
	}
	filters, tenBit, _ := geometry(picture, o)
	format := "yuv420p"
	if tenBit {
		format = "yuv420p10le"
	}
	filters = append(filters, "format="+format)

	// The samples are cut, cropped and scaled once, losslessly, so that each try is compared
	// with exactly what it was given.
	var refs []string
	for i, s := range samples(o.Trim, m.Duration) {
		ref := filepath.Join(work, fmt.Sprintf("ref%d.mkv", i))
		before, after := s.seek()
		args := append(inputArgs(), before...)
		args = append(append(append(args, "-i", in), after...), "-map", "0:"+itoa(picture.Index), "-vf", strings.Join(filters, ","), "-c:v", "ffv1", "-an", ref, "-y")
		if _, err := run(ctx, args); err != nil {
			return "", "", fmt.Errorf("cutting a sample: %w", err)
		}
		refs = append(refs, ref)
	}
	defer func() {
		for _, ref := range refs {
			_ = os.Remove(ref)
		}
	}()

	useVMAF := true
	score := func(value int) (float64, error) {
		total := 0.0
		for i, ref := range refs {
			media, err := Probe(probeBin, ref)
			if err != nil {
				return 0, err
			}
			out := filepath.Join(work, fmt.Sprintf("try%d.mkv", i))
			plan, err := Video(ref, out, media, VideoOptions{
				Codec: o.Codec, Backend: o.Backend, Device: o.Device, CRF: itoa(value),
				Preset: o.Preset, Tune: o.Tune, Profile: o.Profile, Threads: o.Threads,
			})
			if err != nil {
				return 0, err
			}
			if _, err := run(ctx, plan.Args); err != nil {
				return 0, fmt.Errorf("encoding a sample: %w", err)
			}
			got, err := compare(ctx, run, out, ref, format, useVMAF)
			if err != nil && useVMAF && ctx.Err() == nil {
				useVMAF = false
				got, err = compare(ctx, run, out, ref, format, false)
			}
			_ = os.Remove(out)
			if err != nil {
				return 0, fmt.Errorf("measuring quality: %w", err)
			}
			total += got
		}
		return total / float64(len(refs)), nil
	}

	lo, hi := crfRange(o.Codec, o.Backend)
	best, bestScore, tries := -1, 0.0, 0
	for lo <= hi {
		mid := (lo + hi) / 2
		got, err := score(mid)
		if err != nil {
			return "", "", err
		}
		tries++
		progress(min(float64(tries)/6, 1))
		want := float64(target)
		if !useVMAF {
			want = ssimFor(target)
		}
		if got >= want {
			best, bestScore, lo = mid, got, mid+1
		} else {
			hi = mid - 1
		}
	}
	if best < 0 {
		lowest, _ := crfRange(o.Codec, o.Backend)
		return itoa(lowest), fmt.Sprintf("Quality %d could not be reached, so CRF %d was used", target, lowest), nil
	}
	measure := "VMAF " + strconv.FormatFloat(bestScore, 'f', 1, 64)
	if !useVMAF {
		measure = "SSIM " + strconv.FormatFloat(bestScore, 'f', 3, 64)
	}
	return itoa(best), fmt.Sprintf("CRF %d chosen (%s)", best, measure), nil
}

// compare scores an encoded sample against its reference.
func compare(ctx context.Context, run Run, out, ref, format string, vmaf bool) (float64, error) {
	filter, line := "ssim", ssimLine
	if vmaf {
		filter, line = "libvmaf=n_threads=4", vmafLine
	}
	each := "format=" + format + ",settb=AVTB,setpts=PTS-STARTPTS"
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "info", "-i", out, "-i", ref,
		"-lavfi", "[0:v]" + each + "[a];[1:v]" + each + "[b];[a][b]" + filter, "-f", "null", "-"}
	printed, err := run(ctx, args)
	if err != nil {
		return 0, err
	}
	found := line.FindStringSubmatch(printed)
	if found == nil {
		return 0, errors.New("ffmpeg reported no score")
	}
	return strconv.ParseFloat(found[1], 64)
}
