// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package model holds the settings shared by one-off jobs and watch folders.
package model

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	KindImage = "image"
	KindAudio = "audio"
	KindVideo = "video"

	ModeDirectory = "directory"
	ModeOverwrite = "overwrite"

	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusSuccess    = "success"
	StatusSkipped    = "skipped"
	StatusFailed     = "failed"
	StatusCancelled  = "cancelled"
)

// ImageSection is the image part of a one-off job or a watch folder.
type ImageSection struct {
	Enabled        bool   `json:"enabled"`
	Format         string `json:"format"` // empty keeps the source format
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	FitMode        string `json:"fitMode"`
	PreserveAspect bool   `json:"preserveAspect"`
	Quality        int    `json:"quality"`
	SkipMatching   bool   `json:"skipMatching"`
}

// AudioSection is the audio part.
type AudioSection struct {
	Enabled              bool   `json:"enabled"`
	Codec                string `json:"codec"`
	Bitrate              string `json:"bitrate"`
	Container            string `json:"container"`
	SkipMatching         bool   `json:"skipMatching"`
	KeepOriginalIfLarger bool   `json:"keepOriginalIfLarger"`
	CustomFlags          string `json:"customFlags"`
}

// VideoSection is the video part.
type VideoSection struct {
	Enabled              bool   `json:"enabled"`
	VideoCodec           string `json:"videoCodec"`
	AudioCodec           string `json:"audioCodec"`
	Resolution           string `json:"resolution"`
	CRF                  string `json:"crf"`
	Preset               string `json:"preset"`
	Tune                 string `json:"tune"`
	Profile              string `json:"profile"`
	Container            string `json:"container"`
	KeepExtraStreams     bool   `json:"keepExtraStreams"`
	SkipMatching         bool   `json:"skipMatching"`
	KeepOriginalIfLarger bool   `json:"keepOriginalIfLarger"`
	CustomFlags          string `json:"customFlags"`
}

// Sections is the whole settings form.
type Sections struct {
	Image ImageSection `json:"image"`
	Audio AudioSection `json:"audio"`
	Video VideoSection `json:"video"`
}

// SectionEnabled reports whether the named kind is switched on.
func (s Sections) SectionEnabled(kind string) bool {
	switch kind {
	case KindImage:
		return s.Image.Enabled
	case KindAudio:
		return s.Audio.Enabled
	case KindVideo:
		return s.Video.Enabled
	default:
		return false
	}
}

var (
	crfPattern        = regexp.MustCompile(`^\d{1,2}$`)
	bitratePattern    = regexp.MustCompile(`^\d{1,7}[km]?$`)
	resolutionPattern = regexp.MustCompile(`^\d{3,4}p?$`)
	wordPattern       = regexp.MustCompile(`^[a-z0-9_.-]{0,32}$`)
)

// Validate rejects values ffmpeg or the image encoder should never be handed.
func (s Sections) Validate() error {
	if !s.Image.Enabled && !s.Audio.Enabled && !s.Video.Enabled {
		return errors.New("turn on at least one of image, audio or video")
	}
	oneOf := func(what, value string, allowed ...string) error {
		if !slices.Contains(allowed, value) {
			return fmt.Errorf("unknown %s %q", what, value)
		}
		return nil
	}
	if i := s.Image; i.Enabled {
		if err := oneOf("image format", i.Format, "", "jpeg", "png", "webp", "gif", "bmp", "ico"); err != nil {
			return err
		}
		if err := oneOf("fit mode", i.FitMode, "", "fit", "exact"); err != nil {
			return err
		}
		if i.Width < 0 || i.Height < 0 || i.Width > 20000 || i.Height > 20000 {
			return errors.New("width and height must be between 0 and 20000")
		}
		if i.Quality < 0 || i.Quality > 100 {
			return errors.New("quality must be between 1 and 100")
		}
	}
	if a := s.Audio; a.Enabled {
		if err := oneOf("audio codec", a.Codec, "copy", "libmp3lame", "aac", "libopus", "libvorbis", "flac", "pcm_s16le"); err != nil {
			return err
		}
		if err := oneOf("audio container", a.Container, "", "mp3", "m4a", "opus", "ogg", "flac", "wav"); err != nil {
			return err
		}
		if a.Bitrate != "" && !bitratePattern.MatchString(a.Bitrate) {
			return fmt.Errorf("bitrate %q should look like 192k", a.Bitrate)
		}
		if err := checkFlags(a.CustomFlags); err != nil {
			return err
		}
	}
	if v := s.Video; v.Enabled {
		if err := oneOf("video codec", v.VideoCodec, "copy", "libx265", "libx264", "libsvtav1"); err != nil {
			return err
		}
		if err := oneOf("audio codec", v.AudioCodec, "copy", "aac", "ac3"); err != nil {
			return err
		}
		if err := oneOf("container", v.Container, "mkv", "mp4"); err != nil {
			return err
		}
		if v.CRF != "" && !crfPattern.MatchString(v.CRF) {
			return errors.New("CRF must be a number")
		}
		if v.Resolution != "" && !resolutionPattern.MatchString(v.Resolution) {
			return fmt.Errorf("resolution %q should look like 1080p", v.Resolution)
		}
		for _, value := range []string{v.Preset, v.Tune, v.Profile} {
			if !wordPattern.MatchString(value) {
				return fmt.Errorf("unexpected value %q", value)
			}
		}
		if err := checkFlags(v.CustomFlags); err != nil {
			return err
		}
	}
	return nil
}

// checkFlags keeps custom ffmpeg flags from naming other inputs or outputs. It is a guard rail
// for a signed-in admin, not a sandbox.
func checkFlags(flags string) error {
	if len(flags) > 1000 {
		return errors.New("custom flags are too long")
	}
	for _, f := range strings.Fields(strings.NewReplacer(`"`, "", `'`, "").Replace(flags)) {
		if f == "-i" || strings.HasPrefix(f, "/") || strings.Contains(f, "..") || strings.Contains(f, "://") {
			return fmt.Errorf("custom flags cannot contain %q", f)
		}
	}
	return nil
}
