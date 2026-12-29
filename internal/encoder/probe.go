// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// safeInput stops a crafted input from reaching the network or naming other files: playlist and
// concat demuxers are not in the list.
var safeInput = []string{
	"-protocol_whitelist", "file,crypto,data",
	"-format_whitelist", "mov,matroska,avi,mpegts,mpeg,mpegvideo,asf,flv,mp3,aac,flac,wav,w64,ogg,aiff,ac3,eac3,h264,hevc,av1,ivf,obu,ffmetadata",
}

func ProbeBin(ffmpegPath string) string {
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	name := "ffprobe"
	dir := filepath.Dir(ffmpegPath)
	if dir == "." || dir == "" {
		return name
	}
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return name
}

// Stream is one track of a media file.
type Stream struct {
	Index       int     `json:"index"`
	Type        string  `json:"type"`
	Codec       string  `json:"codec"`
	Language    string  `json:"language,omitempty"`
	Title       string  `json:"title,omitempty"`
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	Channels    int     `json:"channels,omitempty"`
	BitRate     int     `json:"bitRate,omitempty"`
	FPS         float64 `json:"fps,omitempty"`
	AttachedPic bool    `json:"attachedPic,omitempty"`
	Rotation    int     `json:"-"`
	Transfer    string  `json:"-"`
	PixFmt      string  `json:"-"`
	DolbyVision bool    `json:"-"`
}

// Media is what ffprobe says about a file.
type Media struct {
	Duration float64           `json:"duration"`
	Tags     map[string]string `json:"-"`
	Streams  []Stream          `json:"streams"`
}

// Video is the picture track, not counting cover art. The size is as displayed.
func (m Media) Video() (Stream, bool) {
	for _, s := range m.Streams {
		if s.Type == "video" && !s.AttachedPic {
			if s.Rotation%180 != 0 {
				s.Width, s.Height = s.Height, s.Width
			}
			return s, true
		}
	}
	return Stream{}, false
}

func (m Media) First(kind string) (Stream, bool) {
	for _, s := range m.Streams {
		if s.Type == kind && !s.AttachedPic {
			return s, true
		}
	}
	return Stream{}, false
}

// Cover is the attached picture, if the file has one.
func (m Media) Cover() (Stream, bool) {
	for _, s := range m.Streams {
		if s.AttachedPic {
			return s, true
		}
	}
	return Stream{}, false
}

// HDR reports whether the picture uses an HDR transfer curve.
func (s Stream) HDR() bool { return s.Transfer == "smpte2084" || s.Transfer == "arib-std-b67" }

// Probe reads a file's streams.
func Probe(bin, path string) (Media, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	args := append([]string{"-v", "error"}, safeInput...)
	args = append(args, "-print_format", "json", "-show_format", "-show_streams", path)
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Media{}, fmt.Errorf("could not read the file: %s", firstLine(stderr.String(), err.Error()))
	}
	return parseProbe(stdout.Bytes())
}

func firstLine(s, fallback string) string {
	if s = strings.TrimSpace(s); s == "" {
		return fallback
	}
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func parseProbe(data []byte) (Media, error) {
	var raw struct {
		Format struct {
			Duration string            `json:"duration"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Index       int               `json:"index"`
			CodecType   string            `json:"codec_type"`
			CodecName   string            `json:"codec_name"`
			Width       int               `json:"width"`
			Height      int               `json:"height"`
			Channels    int               `json:"channels"`
			BitRate     string            `json:"bit_rate"`
			AvgRate     string            `json:"avg_frame_rate"`
			PixFmt      string            `json:"pix_fmt"`
			Transfer    string            `json:"color_transfer"`
			Tags        map[string]string `json:"tags"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
			SideData []struct {
				Type     string  `json:"side_data_type"`
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Media{}, err
	}
	m := Media{Tags: raw.Format.Tags}
	m.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	for _, r := range raw.Streams {
		s := Stream{
			Index: r.Index, Type: r.CodecType, Codec: r.CodecName, Width: r.Width, Height: r.Height,
			Channels: r.Channels, PixFmt: r.PixFmt, Transfer: r.Transfer, AttachedPic: r.Disposition.AttachedPic == 1,
			Language: strings.ToLower(r.Tags["language"]), Title: r.Tags["title"],
		}
		s.BitRate, _ = strconv.Atoi(r.BitRate)
		if num, den, ok := strings.Cut(r.AvgRate, "/"); ok {
			n, _ := strconv.ParseFloat(num, 64)
			if d, _ := strconv.ParseFloat(den, 64); d > 0 {
				s.FPS = n / d
			}
		}
		for _, side := range r.SideData {
			if side.Rotation != 0 {
				s.Rotation = int(side.Rotation)
			}
			if strings.Contains(side.Type, "DOVI") {
				s.DolbyVision = true
			}
		}
		m.Streams = append(m.Streams, s)
	}
	return m, nil
}
