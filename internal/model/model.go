// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package model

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
)

// ImageSection is the image part of a one-off job or a watch folder.
type ImageSection struct {
	Enabled        bool   `json:"enabled"`
	Format         string `json:"format"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	FitMode        string `json:"fit_mode"`
	PreserveAspect bool   `json:"preserve_aspect"`
	Quality        int    `json:"quality"`
}

// AudioSection is the audio part of a one-off job or a watch folder.
type AudioSection struct {
	Enabled              bool   `json:"enabled"`
	Codec                string `json:"codec"`
	Bitrate              string `json:"bitrate"`
	Container            string `json:"container"`
	KeepOriginalIfLarger bool   `json:"keep_original_if_larger"`
	CustomFlags          string `json:"custom_flags"`
}

// VideoSection is the video part of a one-off job or a watch folder.
type VideoSection struct {
	Enabled              bool   `json:"enabled"`
	VideoCodec           string `json:"video_codec"`
	AudioCodec           string `json:"audio_codec"`
	Resolution           string `json:"resolution"`
	CRF                  string `json:"crf"`
	Preset               string `json:"preset"`
	Tune                 string `json:"tune"`
	Profile              string `json:"profile"`
	Container            string `json:"container"`
	KeepExtraStreams     bool   `json:"keep_extra_streams"`
	KeepOriginalIfLarger bool   `json:"keep_original_if_larger"`
	CustomFlags          string `json:"custom_flags"`
}

// Sections is the shared settings form for one-off jobs and watch folders.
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
