// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"fmt"
	"strconv"
	"strings"
)

type VideoEncodeOptions struct {
	TargetResolution              string
	VideoCodec, AudioCodec        string
	CRF, Preset, Tune, Profile    string
	Container, CustomFlags        string
	OriginalWidth, OriginalHeight int
	KeepExtraStreams              bool
	Threads                       int
}

func BuildVideoArgs(inputPath, outputPath string, opt VideoEncodeOptions) []string {
	return buildVideoArgs(inputPath, outputPath, opt)
}

func buildVideoArgs(inputPath, outputPath string, opt VideoEncodeOptions) []string {
	codec := opt.VideoCodec
	if codec == "" {
		codec = "libx265"
	}
	container := opt.Container
	if container == "" {
		container = "mkv"
	}
	args := []string{"-i", inputPath}
	args = append(args, extraStreamArgs(container, opt.CustomFlags, opt.KeepExtraStreams)...)
	if codec != "copy" && opt.TargetResolution != "" {
		targetHeightStr := strings.TrimRight(strings.ToLower(opt.TargetResolution), "p")
		targetHeight, err := strconv.Atoi(targetHeightStr)
		if err == nil && targetHeight > 0 && opt.OriginalHeight > targetHeight {
			scaleWidth := int((float64(opt.OriginalWidth) / float64(opt.OriginalHeight)) * float64(targetHeight))
			if scaleWidth%2 != 0 {
				scaleWidth--
			}
			if scaleWidth < 2 {
				scaleWidth = 2
			}
			args = append(args, "-vf", fmt.Sprintf("scale=%d:%d", scaleWidth, targetHeight))
		}
	}
	args = append(args, "-c:v", codec)
	switch opt.AudioCodec {
	case "aac":
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	case "ac3":
		args = append(args, "-c:a", "ac3", "-b:a", "384k")
	default:
		args = append(args, "-c:a", "copy")
	}
	if codec != "copy" {
		preset := opt.Preset
		if preset == "" && codec != "libsvtav1" {
			preset = "medium"
		}
		if preset != "" {
			args = append(args, "-preset", preset)
		}
		crf := opt.CRF
		if crf == "" {
			if codec == "libsvtav1" {
				crf = "35"
			} else {
				crf = "22"
			}
		}
		args = append(args, "-crf", crf)
		if opt.Tune != "" {
			args = append(args, "-tune", opt.Tune)
		}
		if opt.Profile != "" {
			args = append(args, "-profile:v", opt.Profile)
		}
	}
	if container == "mp4" {
		args = append(args, "-f", "mp4")
		if codec == "libx265" {
			args = append(args, "-tag:v", "hvc1")
		} else if codec == "libsvtav1" {
			args = append(args, "-tag:v", "av01")
		}
	} else {
		args = append(args, "-f", "matroska")
	}
	args = append(args, threadFlags(codec, opt.Threads, opt.CustomFlags)...)
	if opt.CustomFlags != "" {
		args = append(args, ShlexSplit(opt.CustomFlags)...)
	}
	return append(args, outputPath, "-y")
}

func extraStreamArgs(container, customFlags string, keep bool) []string {
	if !keep || hasFlagToken(customFlags, "-map") {
		return nil
	}
	if container == "mp4" {
		return []string{"-map", "0:v?", "-map", "0:a?"}
	}
	return []string{"-map", "0", "-c:s", "copy", "-c:t", "copy"}
}

func threadFlags(codec string, threads int, customFlags string) []string {
	if threads <= 0 {
		return nil
	}
	var args []string
	if !hasFlagToken(customFlags, "-threads") {
		args = append(args, "-threads", strconv.Itoa(threads))
	}
	switch codec {
	case "libx265":
		if !hasFlagToken(customFlags, "-x265-params") {
			args = append(args, "-x265-params", fmt.Sprintf("pools=%d", threads))
		}
	case "libsvtav1":
		if !hasFlagToken(customFlags, "-svtav1-params") {
			args = append(args, "-svtav1-params", fmt.Sprintf("lp=%d", threads))
		}
	}
	return args
}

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

func ShouldSkipVideo(probedCodec, probedHeight, targetResolution, videoCodec string) (bool, string) {
	if videoCodec == "copy" {
		return false, ""
	}
	target := ProbeCodecName(videoCodec)
	if target == "" || probedCodec != target {
		return false, ""
	}
	label := codecLabel(target)
	if targetResolution == "" {
		return true, fmt.Sprintf("Already %s - no re-encode needed", label)
	}
	currentHeight, _ := strconv.Atoi(strings.TrimSpace(probedHeight))
	targetHeight, _ := strconv.Atoi(strings.TrimRight(strings.ToLower(targetResolution), "p"))
	if currentHeight > 0 && targetHeight > 0 && currentHeight <= targetHeight {
		return true, fmt.Sprintf("Already %s at %dp (target: %s)", label, currentHeight, targetResolution)
	}
	return false, ""
}

func VideoExtension(container string) string {
	if strings.EqualFold(container, "mp4") {
		return ".mp4"
	}
	return ".mkv"
}
