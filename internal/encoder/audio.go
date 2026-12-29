// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"fmt"
	"strconv"
	"strings"
)

type AudioEncodeOptions struct {
	Codec, Bitrate, Container string
	Loudness                  bool
	Channels                  int
	Trim                      Trim
	Threads                   int
	// Cover is set to copy the file's attached picture, where the container can hold one that way.
	Cover bool
	// Metadata is an ffmetadata file to take tags from, used to carry cover art into Ogg.
	Metadata string
}

// CoverContainer reports whether a container stores cover art as a picture stream.
func CoverContainer(container string) bool {
	return container == "mp3" || container == "m4a" || container == "flac"
}

// Audio plans an audio conversion of a probed file.
func Audio(in, out string, m Media, opt AudioEncodeOptions) (Plan, error) {
	opt = NormalizeAudioOptions(opt)
	track, ok := m.First("audio")
	if !ok {
		return Plan{}, fmt.Errorf("the file has no sound")
	}
	p := Plan{Args: inputArgs()}
	before, after := opt.Trim.seek()
	p.add(before...)
	p.add("-i", in)
	if opt.Metadata != "" {
		p.add("-f", "ffmetadata", "-i", opt.Metadata)
	}
	p.add(after...)
	p.add("-map", "0:"+itoa(track.Index))
	cover, hasCover := m.Cover()
	if hasCover && opt.Cover && CoverContainer(opt.Container) {
		p.add("-map", "0:"+itoa(cover.Index), "-c:v", "copy", "-disposition:v", "attached_pic")
	}
	p.add("-map_metadata", "0")
	if opt.Metadata != "" {
		p.add("-map_metadata", "1")
	}
	// Ogg files keep their tags on the track rather than the file.
	if opt.Container == "ogg" || opt.Container == "opus" {
		p.add("-map_metadata:s:a:0", "0:g")
		if opt.Metadata != "" {
			p.add("-map_metadata:s:a:0", "1:g")
		}
	}
	switch opt.Codec {
	case "copy", "flac", "pcm_s16le":
		p.add("-c:a", opt.Codec)
	default:
		p.add("-c:a", opt.Codec)
		if br := NormalizeAudioBitrate(opt.Bitrate); br != "" {
			p.add("-b:a", br)
		}
	}
	if opt.Loudness {
		rate := "48000"
		if opt.Codec == "libmp3lame" || opt.Codec == "flac" || opt.Codec == "pcm_s16le" {
			rate = "44100"
		}
		p.add("-af", loudnorm+",aresample="+rate)
	}
	if opt.Channels > 0 {
		p.add("-ac", itoa(opt.Channels))
	}
	if f := audioMuxer(opt.Container); f != "" {
		p.add("-f", f)
	}
	if opt.Threads > 0 {
		p.add("-threads", itoa(opt.Threads))
	}
	p.add(out, "-y")
	return p, nil
}

func NormalizeAudioOptions(opt AudioEncodeOptions) AudioEncodeOptions {
	codec := strings.ToLower(strings.TrimSpace(opt.Codec))
	switch codec {
	case "", "mp3":
		codec = "libmp3lame"
	case "opus":
		codec = "libopus"
	case "vorbis":
		codec = "libvorbis"
	case "wav":
		codec = "pcm_s16le"
	}
	opt.Codec = codec
	if opt.Container == "" {
		opt.Container = audioContainer(codec)
	}
	if opt.Bitrate == "" && audioNeedsBitrate(codec) {
		opt.Bitrate = defaultAudioBitrate(codec)
	}
	return opt
}

func audioContainer(codec string) string {
	switch codec {
	case "libmp3lame":
		return "mp3"
	case "aac":
		return "m4a"
	case "libopus":
		return "opus"
	case "libvorbis":
		return "ogg"
	case "flac":
		return "flac"
	case "pcm_s16le":
		return "wav"
	default:
		return ""
	}
}

func audioMuxer(container string) string {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "mp3":
		return "mp3"
	case "m4a", "mp4":
		return "ipod"
	case "opus":
		return "opus"
	case "ogg":
		return "ogg"
	case "flac":
		return "flac"
	case "wav":
		return "wav"
	default:
		return ""
	}
}

func audioNeedsBitrate(codec string) bool {
	switch codec {
	case "flac", "pcm_s16le", "copy":
		return false
	default:
		return true
	}
}

func defaultAudioBitrate(codec string) string {
	switch codec {
	case "libmp3lame":
		return "320k"
	case "libopus":
		return "128k"
	default:
		return "192k"
	}
}

func NormalizeAudioBitrate(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, "bps")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasSuffix(s, "k") || strings.HasSuffix(s, "m") {
		return s
	}
	if _, err := strconv.Atoi(s); err == nil {
		return s + "k"
	}
	return s
}

func audioBitrateBps(s string) int {
	s = NormalizeAudioBitrate(s)
	if s == "" {
		return 0
	}
	mult := 1
	switch {
	case strings.HasSuffix(s, "k"):
		mult = 1000
		s = strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "m"):
		mult = 1000000
		s = strings.TrimSuffix(s, "m")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n * mult
}

func probeAudioCodecName(ffmpegCodec string) string {
	switch strings.ToLower(strings.TrimSpace(ffmpegCodec)) {
	case "libmp3lame", "mp3":
		return "mp3"
	case "aac":
		return "aac"
	case "libopus", "opus":
		return "opus"
	case "libvorbis", "vorbis":
		return "vorbis"
	case "flac":
		return "flac"
	case "pcm_s16le", "wav":
		return "pcm"
	default:
		return ""
	}
}

func ShouldSkipAudio(probedCodec string, probedBps int, ffmpegCodec, bitrate string) (bool, string) {
	opt := NormalizeAudioOptions(AudioEncodeOptions{Codec: ffmpegCodec, Bitrate: bitrate})
	if opt.Codec == "copy" {
		return false, ""
	}
	target := probeAudioCodecName(opt.Codec)
	if target == "" {
		return false, ""
	}
	if target == "pcm" {
		if !strings.HasPrefix(probedCodec, "pcm_") {
			return false, ""
		}
		return true, "Already WAV/PCM"
	}
	if probedCodec != target {
		return false, ""
	}
	label := strings.ToUpper(target)
	if !audioNeedsBitrate(opt.Codec) {
		return true, fmt.Sprintf("Already %s", label)
	}
	targetBps := audioBitrateBps(opt.Bitrate)
	if targetBps <= 0 {
		return true, fmt.Sprintf("Already %s", label)
	}
	if probedBps <= 0 {
		return false, ""
	}
	if probedBps+20000 >= targetBps {
		return true, fmt.Sprintf("Already %s at %dkbps (target: %s)", label, probedBps/1000, NormalizeAudioBitrate(opt.Bitrate))
	}
	return false, ""
}

func AudioExtension(container, codec string) string {
	opt := NormalizeAudioOptions(AudioEncodeOptions{Codec: codec, Container: container})
	switch strings.ToLower(opt.Container) {
	case "mp3":
		return ".mp3"
	case "m4a", "mp4":
		return ".m4a"
	case "opus":
		return ".opus"
	case "ogg":
		return ".ogg"
	case "flac":
		return ".flac"
	case "wav":
		return ".wav"
	default:
		return ".mp3"
	}
}
