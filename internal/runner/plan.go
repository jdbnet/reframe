// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"errors"
	"strings"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/model"
)

func trim(start, end string) encoder.Trim {
	return encoder.Trim{Start: model.Seconds(start), End: model.Seconds(end)}
}

// VideoOptions maps a saved section to the ffmpeg argument builder.
func VideoOptions(v model.VideoSection, threads int) encoder.VideoOptions {
	return encoder.VideoOptions{
		Codec: v.VideoCodec, AudioCodec: v.AudioCodec, Container: v.Container, Resolution: v.Resolution,
		CRF: v.CRF, Preset: v.Preset, Tune: v.Tune, Profile: v.Profile, KeepExtraStreams: v.KeepExtraStreams,
		AudioLanguages: v.AudioLanguages, SubtitleLanguages: v.SubtitleLanguages, ToSDR: v.HDR == "sdr",
		Deinterlace: v.Deinterlace, Loudness: v.Loudness, FPS: v.FPS,
		Trim: trim(v.TrimStart, v.TrimEnd), Threads: threads,
	}
}

// useHardware puts the chosen graphics encoder into opt. "auto" falls back to the processor and
// says so; asking for one by name that is not there is an error.
func (r Runner) useHardware(choice string, opt *encoder.VideoOptions) (note string, err error) {
	if choice == "" || opt.Codec == "copy" {
		return "", nil
	}
	if r.Hardware != nil {
		if h, ok := r.Hardware.Pick(choice, opt.Codec); ok {
			opt.Backend, opt.Device = h.Backend, h.Device
			return "", nil
		}
	}
	if choice == "auto" {
		return "No graphics encoder for this codec, so the processor was used", nil
	}
	return "", errors.New("the chosen graphics encoder is not available for this codec")
}

// AudioOptions maps a saved section to the ffmpeg argument builder.
func AudioOptions(a model.AudioSection, threads int) encoder.AudioEncodeOptions {
	return encoder.AudioEncodeOptions{
		Codec: a.Codec, Bitrate: a.Bitrate, Container: a.Container, Loudness: a.Loudness, Channels: a.Channels,
		Trim: trim(a.TrimStart, a.TrimEnd), Threads: threads, Cover: true,
	}
}

// audioChanges reports whether settings alter the sound beyond its codec.
func audioChanges(a model.AudioSection, m encoder.Media) bool {
	track, _ := m.First("audio")
	return a.Loudness || a.TrimStart != "" || a.TrimEnd != "" || (a.Channels > 0 && a.Channels != track.Channels)
}

// videoChanges reports whether settings alter the video beyond its codec and size.
func videoChanges(v model.VideoSection, m encoder.Media) bool {
	picture, _ := m.Video()
	if v.Loudness || v.CropBars || v.Deinterlace || v.TrimStart != "" || v.TrimEnd != "" {
		return true
	}
	if (v.HDR == "sdr" && picture.HDR()) || (v.FPS > 0 && picture.FPS > float64(v.FPS)+0.5) {
		return true
	}
	for _, s := range m.Streams {
		var languages string
		switch s.Type {
		case "audio":
			languages = v.AudioLanguages
		case "subtitle":
			languages = v.SubtitleLanguages
		}
		if languages == "none" {
			return true
		}
		if languages != "" && s.Language != "" && s.Language != "und" && !strings.Contains(","+languages+",", ","+s.Language+",") {
			return true
		}
	}
	return false
}

// expectedLength is how long the output should be, given what is being cut.
func expectedLength(t encoder.Trim, duration float64) (float64, error) {
	if duration > 0 && t.Start >= duration {
		return 0, errors.New("the trim starts after the end of the file")
	}
	return t.Length(duration), nil
}
