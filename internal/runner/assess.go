// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
)

// Assessment is what converting one file would involve, without doing it.
type Assessment struct {
	Size int64
	// Skip means the file already matches the settings.
	Skip bool
	// Group describes what the file is now, such as "H.264 1080p".
	Group string
	// Estimate is a rough guess at the converted size, from typical results rather than this
	// file's content.
	Estimate int64
}

// Assess looks at a file's details only.
func (r Runner) Assess(path, kind string, sections model.Sections) (Assessment, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Assessment{}, err
	}
	a := Assessment{Size: info.Size(), Estimate: info.Size()}
	if kind == model.KindImage {
		format, cfg, err := image.Info(path)
		if err != nil {
			return a, err
		}
		a.Group = strings.ToUpper(string(format))
		a.Skip, _ = r.Skip(path, kind, sections)
		if !a.Skip {
			a.Estimate = scaled(a.Size, imageRatio(string(format), cfg.Width, cfg.Height, sections.Image))
		}
		return a, nil
	}
	media, err := encoder.Probe(encoder.ProbeBin(r.FFmpegPath), path)
	if err != nil {
		return a, err
	}
	a.Skip, _ = skipMedia(kind, sections, media)
	switch kind {
	case model.KindAudio:
		track, ok := media.First("audio")
		if !ok {
			return a, fmt.Errorf("the file has no sound")
		}
		a.Group = codecName(track.Codec)
		if !a.Skip {
			a.Estimate = audioEstimate(sections.Audio, media, a.Size)
		}
	default:
		picture, ok := media.Video()
		if !ok {
			return a, fmt.Errorf("the file has no picture")
		}
		a.Group = fmt.Sprintf("%s %s", codecName(picture.Codec), resolutionLabel(picture.Width, picture.Height))
		if !a.Skip {
			a.Estimate = scaled(a.Size, videoRatio(picture, sections.Video))
		}
	}
	return a, nil
}

// codecName is how people write a codec.
func codecName(codec string) string {
	if name, ok := map[string]string{"h264": "H.264", "hevc": "H.265", "mpeg2video": "MPEG-2", "vorbis": "Vorbis", "opus": "Opus"}[codec]; ok {
		return name
	}
	return strings.ToUpper(codec)
}

func scaled(size int64, ratio float64) int64 { return int64(float64(size) * ratio) }

func resolutionLabel(w, h int) string {
	long, short := max(w, h), min(w, h)
	for _, r := range []struct{ long, short int }{{3840, 2160}, {2560, 1440}, {1920, 1080}, {1280, 720}} {
		// Widescreen films are short of the full height, so either side counts.
		if long >= r.long*9/10 || short >= r.short*9/10 {
			return fmt.Sprintf("%dp", r.short)
		}
	}
	return "SD"
}

// typicalBits is how many bits each codec needs for the same picture, with H.264 as 1.
var typicalBits = map[string]float64{"h264": 1, "hevc": 0.6, "av1": 0.5, "vp9": 0.65}

func videoRatio(picture encoder.Stream, v model.VideoSection) float64 {
	if v.VideoCodec == "copy" {
		return 1
	}
	from, ok := typicalBits[picture.Codec]
	if !ok {
		// MPEG-2 and the like need far more than H.264.
		from = 1.6
	}
	ratio := typicalBits[encoder.ProbeCodecName(v.VideoCodec)] / from
	if w, h, ok := encoder.ScaleTo(picture.Width, picture.Height, v.Resolution); ok {
		ratio *= math.Pow(float64(w*h)/float64(picture.Width*picture.Height), 0.75)
	}
	// Encoding something again never comes out much bigger in practice.
	return min(ratio, 1.1)
}

func audioEstimate(a model.AudioSection, m encoder.Media, size int64) int64 {
	opt := encoder.NormalizeAudioOptions(AudioOptions(a, 0))
	length := trim(a.TrimStart, a.TrimEnd).Length(m.Duration)
	var bps float64
	switch opt.Codec {
	case "copy":
		return size
	case "flac":
		bps = 850_000
	case "pcm_s16le":
		bps = 1_411_200
	default:
		bitrate := strings.TrimSuffix(encoder.NormalizeAudioBitrate(opt.Bitrate), "k")
		var k float64
		if _, err := fmt.Sscan(bitrate, &k); err != nil {
			return size
		}
		bps = k * 1000
	}
	return int64(length * bps / 8)
}

var typicalImage = map[string]float64{"jpeg": 1, "webp": 0.7, "avif": 0.5, "heic": 0.5, "png": 4, "bmp": 12, "gif": 2, "ico": 4}

func imageRatio(format string, width, height int, s model.ImageSection) float64 {
	to := s.Format
	if to == "" {
		to = format
	}
	ratio := 1.0
	if from, ok := typicalImage[format]; ok && typicalImage[to] > 0 {
		ratio = typicalImage[to] / from
	}
	factor := 1.0
	if s.Width > 0 && width > 0 {
		factor = min(factor, float64(s.Width)/float64(width))
	}
	if s.Height > 0 && height > 0 {
		factor = min(factor, float64(s.Height)/float64(height))
	}
	return ratio * factor * factor
}
