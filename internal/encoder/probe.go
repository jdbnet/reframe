// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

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

func ProbeField(bin, path string, args ...string) (string, error) {
	if bin == "" {
		bin = "ffprobe"
	}
	cmdArgs := append([]string{"-v", "error", "-protocol_whitelist", "file,crypto,data"}, args...)
	cmdArgs = append(cmdArgs, path)
	cmd := exec.Command(bin, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("%w (%s)", err, msg)
		}
		return "", err
	}
	return firstField(stdout.Bytes()), nil
}

func probeRaw(bin, path string, args ...string) (string, error) {
	if bin == "" {
		bin = "ffprobe"
	}
	cmdArgs := append([]string{"-v", "error", "-protocol_whitelist", "file,crypto,data"}, args...)
	cmdArgs = append(cmdArgs, path)
	cmd := exec.Command(bin, cmdArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(stdout.Bytes()))
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	return line, nil
}

func firstField(out []byte) string {
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.EqualFold(line, "n/a") {
			continue
		}
		if i := strings.IndexByte(line, ','); i > 0 {
			line = strings.TrimSpace(line[:i])
		}
		return line
	}
	return ""
}

func ProbeDuration(bin, path string) float64 {
	s, err := ProbeField(bin, path, "-show_entries", "format=duration", "-of", "csv=p=0")
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func ProbeVideo(bin, path string) (codec, height string, width, heightPx int) {
	codec, _ = ProbeField(bin, path, "-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0")
	wh, err := probeRaw(bin, path, "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0")
	if err == nil {
		parts := strings.Split(wh, ",")
		if len(parts) >= 1 {
			width, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
		}
		if len(parts) >= 2 {
			heightPx, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
			height = strconv.Itoa(heightPx)
		}
	}
	if height == "" {
		height, _ = ProbeField(bin, path, "-select_streams", "v:0", "-show_entries", "stream=height", "-of", "csv=p=0")
		heightPx, _ = strconv.Atoi(height)
	}
	return codec, height, width, heightPx
}

func ProbeAudioBitrate(bin, path string) (codec string, bps int) {
	codec, _ = ProbeField(bin, path, "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0")
	s, err := ProbeField(bin, path, "-select_streams", "a:0", "-show_entries", "stream=bit_rate", "-of", "csv=p=0")
	if err == nil {
		bps, _ = strconv.Atoi(s)
	}
	return codec, bps
}

func Validate(bin, path string) error {
	_, err := ProbeField(bin, path, "-show_format", "-show_streams")
	return err
}
