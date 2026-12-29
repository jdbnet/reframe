// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Backends are the ways a video can be encoded on a graphics card.
const (
	Software = ""
	NVENC    = "nvenc"
	QSV      = "qsv"
	VAAPI    = "vaapi"
)

type VideoOptions struct {
	Codec, AudioCodec, Container string
	Resolution                   string
	CRF, Preset, Tune, Profile   string
	Backend, Device              string
	KeepExtraStreams             bool
	AudioLanguages               string
	SubtitleLanguages            string
	ToSDR, Deinterlace, Loudness bool
	FPS                          int
	Crop                         string // "w:h:x:y"
	Trim                         Trim
	Threads                      int
}

// HardwareEncoder names the encoder a backend uses for a codec.
func HardwareEncoder(backend, codec string) string {
	family := map[string]string{"libx265": "hevc", "libx264": "h264", "libsvtav1": "av1"}[codec]
	if family == "" || backend == Software {
		return ""
	}
	return family + "_" + backend
}

func normalise(o VideoOptions) VideoOptions {
	if o.Codec == "" {
		o.Codec = "libx265"
	}
	if o.Container == "" {
		o.Container = "mkv"
	}
	if o.AudioCodec == "" {
		o.AudioCodec = "copy"
	}
	return o
}

// ScaleTo returns the size that fits a picture inside a resolution cap, whichever way up it is.
// "1080p" allows 1920 on the long side and 1080 on the short one. ok is false when it already fits.
func ScaleTo(width, height int, resolution string) (w, h int, ok bool) {
	short, err := strconv.Atoi(strings.TrimRight(strings.ToLower(resolution), "p"))
	if err != nil || short <= 0 || width <= 0 || height <= 0 {
		return width, height, false
	}
	long := int(math.Round(float64(short) * 16 / 9))
	factor := math.Min(float64(long)/float64(max(width, height)), float64(short)/float64(min(width, height)))
	if factor >= 1 {
		return width, height, false
	}
	even := func(n int) int { return max(2, int(math.Round(float64(n)*factor/2))*2) }
	return even(width), even(height), true
}

// copyable audio can be put in an MP4 as it is.
var mp4Audio = []string{"aac", "mp3", "ac3", "eac3", "alac", "opus", "flac", "mp2"}

var textSubtitles = []string{"subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text"}

// Video plans a video conversion of a probed file.
func Video(in, out string, m Media, o VideoOptions) (Plan, error) {
	o = normalise(o)
	picture, ok := m.Video()
	if !ok {
		return Plan{}, fmt.Errorf("the file has no picture")
	}
	p := Plan{Args: inputArgs()}
	copying := o.Codec == "copy"
	encoder := o.Codec
	if hw := HardwareEncoder(o.Backend, o.Codec); hw != "" && !copying {
		encoder = hw
		if o.Backend == VAAPI {
			p.add("-vaapi_device", o.Device)
		}
		if o.Backend == QSV {
			p.add("-init_hw_device", "qsv=hw:hw,child_device="+o.Device)
		}
	}
	before, after := o.Trim.seek()
	p.add(before...)
	p.add("-i", in)
	p.add(after...)

	p.add("-map", "0:"+itoa(picture.Index))
	p.addAudio(m, o)
	if o.Container == "mkv" || o.Container == "mp4" {
		p.addSubtitles(m, o)
	}
	if o.Container == "mkv" && o.KeepExtraStreams {
		p.add("-map", "0:t?", "-c:t", "copy")
	}

	if copying {
		p.add("-c:v", "copy")
	} else {
		p.addPicture(picture, encoder, o)
	}
	if o.Container == "mp4" {
		p.add("-f", "mp4", "-movflags", "+faststart")
		switch {
		case o.Codec == "libx265" || (copying && picture.Codec == "hevc"):
			p.add("-tag:v", "hvc1")
		case o.Codec == "libsvtav1":
			p.add("-tag:v", "av01")
		}
	} else {
		p.add("-f", "matroska")
	}
	if o.Threads > 0 {
		p.add("-threads", itoa(o.Threads))
		if encoder == "libx265" {
			p.add("-x265-params", "pools="+itoa(o.Threads))
		}
	}
	p.add(out, "-y")
	return p, nil
}

func wanted(s Stream, languages string) bool {
	// A track that does not say its language is kept rather than guessed about.
	return languages == "" || s.Language == "" || s.Language == "und" || slices.Contains(strings.Split(languages, ","), s.Language)
}

func (p *Plan) addAudio(m Media, o VideoOptions) {
	var all, chosen []Stream
	for _, s := range m.Streams {
		if s.Type == "audio" {
			all = append(all, s)
			if wanted(s, o.AudioLanguages) {
				chosen = append(chosen, s)
			}
		}
	}
	if len(chosen) == 0 && len(all) > 0 {
		chosen = all
		p.note("No audio track matched the chosen languages, so all were kept")
	}
	if !o.KeepExtraStreams && len(chosen) > 1 {
		chosen = chosen[:1]
	}
	for i, s := range chosen {
		p.add("-map", "0:"+itoa(s.Index))
		codec := o.AudioCodec
		if o.Container == "mp4" && codec == "copy" && !slices.Contains(mp4Audio, s.Codec) {
			codec = "aac"
			p.note(strings.ToUpper(s.Codec) + " audio converted to AAC to fit in MP4")
		}
		if o.Loudness && codec == "copy" {
			codec = "aac"
		}
		p.add("-c:"+specifier("a", i), codec)
		switch codec {
		case "aac":
			p.add("-b:"+specifier("a", i), "192k")
		case "ac3":
			p.add("-b:"+specifier("a", i), "384k")
		}
		if o.Loudness {
			// loudnorm works at 192 kHz; come back to a normal rate.
			p.add("-filter:"+specifier("a", i), loudnorm+",aresample=48000")
		}
	}
}

func (p *Plan) addSubtitles(m Media, o VideoOptions) {
	if !o.KeepExtraStreams || o.SubtitleLanguages == "none" {
		return
	}
	n, dropped := 0, 0
	for _, s := range m.Streams {
		if s.Type != "subtitle" || !wanted(s, o.SubtitleLanguages) {
			continue
		}
		codec := "copy"
		switch {
		case o.Container == "mp4" && slices.Contains(textSubtitles, s.Codec):
			codec = "mov_text"
		case o.Container == "mp4":
			dropped++
			continue
		case s.Codec == "mov_text" || s.Codec == "text":
			codec = "srt"
		}
		p.add("-map", "0:"+itoa(s.Index), "-c:"+specifier("s", n), codec)
		n++
	}
	if dropped > 0 {
		p.note("Picture subtitles cannot go in MP4 and were left out")
	}
}

// softwarePresets in order, for translating to what the graphics encoders call them.
var softwarePresets = []string{"ultrafast", "superfast", "veryfast", "faster", "fast", "medium", "slow", "slower", "veryslow"}

func hardwarePreset(backend, preset string) []string {
	rank := slices.Index(softwarePresets, preset)
	if n, err := strconv.Atoi(preset); err == nil {
		// SVT-AV1 counts the other way: 12 is fastest.
		rank = max(0, min(8, (12-n)*8/10))
	}
	if rank < 0 {
		rank = 5
	}
	switch backend {
	case NVENC:
		return []string{"-preset", "p" + itoa(1+rank*6/8)}
	case QSV:
		return []string{"-preset", softwarePresets[max(2, rank)]}
	}
	return nil
}

// geometry is what has to be done to the picture before it is encoded.
func geometry(picture Stream, o VideoOptions) (filters []string, tenBit bool, notes []string) {
	if o.Deinterlace {
		filters = append(filters, "bwdif=mode=send_frame:deint=interlaced")
	}
	width, height := picture.Width, picture.Height
	if o.Crop != "" {
		filters = append(filters, "crop="+o.Crop)
		parts := strings.Split(o.Crop, ":")
		if len(parts) == 4 {
			width, _ = strconv.Atoi(parts[0])
			height, _ = strconv.Atoi(parts[1])
		}
	}
	if w, h, ok := ScaleTo(width, height, o.Resolution); ok {
		filters = append(filters, fmt.Sprintf("scale=%d:%d", w, h))
	}
	if o.FPS > 0 && picture.FPS > float64(o.FPS)+0.5 {
		filters = append(filters, "fps="+itoa(o.FPS))
	}
	hdr := picture.HDR()
	// 8-bit H.264 is what players can be relied on to handle, so HDR cannot survive it.
	toSDR := hdr && (o.ToSDR || o.Codec == "libx264")
	if toSDR {
		filters = append(filters, toneMap...)
		notes = append(notes, "HDR converted to standard range")
	}
	if picture.DolbyVision {
		notes = append(notes, "Dolby Vision information is not carried over")
	}
	return filters, !toSDR && o.Codec != "libx264" && (hdr || strings.Contains(picture.PixFmt, "10")), notes
}

var toneMap = []string{"zscale=t=linear:npl=100", "format=gbrpf32le", "zscale=p=bt709",
	"tonemap=hable:desat=0", "zscale=t=bt709:m=bt709:r=tv", "format=yuv420p"}

func (p *Plan) addPicture(picture Stream, encoder string, o VideoOptions) {
	filters, tenBit, notes := geometry(picture, o)
	p.Notes = append(p.Notes, notes...)
	format := "yuv420p"
	if tenBit {
		format = "p010le"
	}
	switch o.Backend {
	case VAAPI:
		upload := "nv12"
		if tenBit {
			upload = "p010"
		}
		filters = append(filters, "format="+upload, "hwupload")
	case NVENC, QSV:
		filters = append(filters, "format="+map[bool]string{true: "p010le", false: "nv12"}[tenBit])
	default:
		if o.Codec == "libx264" {
			filters = append(filters, "format="+format)
		}
	}
	if len(filters) > 0 {
		p.add("-vf", strings.Join(filters, ","))
	}
	p.add("-c:v", encoder)

	crf := o.CRF
	if crf == "" {
		crf = "22"
		if o.Codec == "libsvtav1" {
			crf = "35"
		}
	}
	switch o.Backend {
	case NVENC:
		p.add(hardwarePreset(o.Backend, o.Preset)...)
		p.add("-rc", "vbr", "-cq", crf, "-b:v", "0")
	case QSV:
		p.add(hardwarePreset(o.Backend, o.Preset)...)
		p.add("-global_quality", crf)
	case VAAPI:
		p.add("-rc_mode", "CQP", "-qp", crf)
	default:
		preset := o.Preset
		if preset == "" && o.Codec != "libsvtav1" {
			preset = "medium"
		}
		if preset != "" {
			p.add("-preset", preset)
		}
		p.add("-crf", crf)
		if o.Tune != "" {
			p.add("-tune", o.Tune)
		}
		if o.Profile != "" {
			p.add("-profile:v", o.Profile)
		}
	}
}

// ProbeCodecName is what ffprobe calls the output of an encoder.
func ProbeCodecName(videoCodec string) string {
	switch videoCodec {
	case "libx264":
		return "h264"
	case "libsvtav1":
		return "av1"
	case "copy":
		return ""
	default:
		return "hevc"
	}
}

func codecLabel(probed string) string {
	switch probed {
	case "h264":
		return "H.264"
	case "av1":
		return "AV1"
	default:
		return "HEVC"
	}
}

// ShouldSkipVideo reports whether the picture is already what was asked for.
func ShouldSkipVideo(picture Stream, resolution, videoCodec string) (bool, string) {
	target := ProbeCodecName(videoCodec)
	if videoCodec == "copy" || picture.Codec != target {
		return false, ""
	}
	if _, _, bigger := ScaleTo(picture.Width, picture.Height, resolution); bigger {
		return false, ""
	}
	return true, fmt.Sprintf("Already %s at %dx%d", codecLabel(target), picture.Width, picture.Height)
}

// VideoExtension is the file extension for a container.
func VideoExtension(container string) string {
	if strings.EqualFold(container, "mp4") {
		return ".mp4"
	}
	return ".mkv"
}
