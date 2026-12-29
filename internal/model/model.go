// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package model holds the settings shared by one-off jobs and watch folders.
package model

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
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
	// RemoveLocation drops where a photo was taken and keeps the rest of its details.
	RemoveLocation bool `json:"removeLocation"`
}

// AudioSection is the audio part.
type AudioSection struct {
	Enabled              bool   `json:"enabled"`
	Codec                string `json:"codec"`
	Bitrate              string `json:"bitrate"`
	Container            string `json:"container"`
	SkipMatching         bool   `json:"skipMatching"`
	KeepOriginalIfLarger bool   `json:"keepOriginalIfLarger"`
	Loudness             bool   `json:"loudness"` // even out to -16 LUFS
	Channels             int    `json:"channels"` // 0 keeps them
	TrimStart            string `json:"trimStart"`
	TrimEnd              string `json:"trimEnd"`
}

// VideoSection is the video part.
type VideoSection struct {
	Enabled              bool   `json:"enabled"`
	VideoCodec           string `json:"videoCodec"`
	Hardware             string `json:"hardware"` // "", "auto", "nvenc", "qsv" or "vaapi"
	AudioCodec           string `json:"audioCodec"`
	Resolution           string `json:"resolution"`
	CRF                  string `json:"crf"`
	TargetQuality        int    `json:"targetQuality"` // a VMAF score; 0 uses CRF
	Preset               string `json:"preset"`
	Tune                 string `json:"tune"`
	Profile              string `json:"profile"`
	Container            string `json:"container"`
	KeepExtraStreams     bool   `json:"keepExtraStreams"`
	AudioLanguages       string `json:"audioLanguages"`    // "eng,jpn"; empty keeps all
	SubtitleLanguages    string `json:"subtitleLanguages"` // "none" drops them
	HDR                  string `json:"hdr"`               // "" keeps it, "sdr" tone-maps
	Deinterlace          bool   `json:"deinterlace"`
	CropBars             bool   `json:"cropBars"`
	FPS                  int    `json:"fps"` // a ceiling; 0 keeps it
	Loudness             bool   `json:"loudness"`
	TrimStart            string `json:"trimStart"`
	TrimEnd              string `json:"trimEnd"`
	SkipMatching         bool   `json:"skipMatching"`
	KeepOriginalIfLarger bool   `json:"keepOriginalIfLarger"`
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
	languagePattern   = regexp.MustCompile(`^([a-z]{2,3}(,[a-z]{2,3}){0,19})?$`)
	timePattern       = regexp.MustCompile(`^((\d{1,3}:)?[0-5]?\d:[0-5]?\d|\d{1,6})(\.\d{1,3})?$`)
)

// Seconds reads "90", "1:30" or "0:01:30"; an empty or unreadable time is 0.
func Seconds(t string) float64 {
	total := 0.0
	for _, part := range strings.Split(t, ":") {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total
}

func checkTrim(start, end string) error {
	for _, t := range []string{start, end} {
		if t != "" && !timePattern.MatchString(t) {
			return fmt.Errorf("time %q should look like 1:30", t)
		}
	}
	if end != "" && Seconds(end) <= Seconds(start) {
		return errors.New("the end time must be after the start time")
	}
	return nil
}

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
		if err := oneOf("image format", i.Format, "", "jpeg", "png", "webp", "avif", "heic", "gif", "bmp", "ico"); err != nil {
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
		if a.Channels != 0 && a.Channels != 1 && a.Channels != 2 {
			return errors.New("channels must be mono or stereo")
		}
		if a.Codec == "copy" && (a.Loudness || a.Channels != 0) {
			return errors.New("loudness and channels need a codec other than copy")
		}
		if err := checkTrim(a.TrimStart, a.TrimEnd); err != nil {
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
		if err := oneOf("hardware", v.Hardware, "", "auto", "nvenc", "qsv", "vaapi"); err != nil {
			return err
		}
		if err := oneOf("HDR choice", v.HDR, "", "sdr"); err != nil {
			return err
		}
		if v.TargetQuality != 0 && (v.TargetQuality < 80 || v.TargetQuality > 99) {
			return errors.New("target quality must be between 80 and 99")
		}
		if v.FPS < 0 || v.FPS > 240 {
			return errors.New("frame rate must be between 0 and 240")
		}
		if v.VideoCodec == "copy" && (v.Deinterlace || v.CropBars || v.FPS > 0 || v.HDR != "" || v.TargetQuality > 0) {
			return errors.New("picture changes need a video codec other than copy")
		}
		for _, l := range []string{v.AudioLanguages, v.SubtitleLanguages} {
			if l != "none" && !languagePattern.MatchString(l) {
				return fmt.Errorf("languages %q should look like eng,jpn", l)
			}
		}
		if err := checkTrim(v.TrimStart, v.TrimEnd); err != nil {
			return err
		}
	}
	return nil
}
