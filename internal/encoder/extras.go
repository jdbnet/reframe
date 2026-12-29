// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var cropLine = regexp.MustCompile(`crop=(\d+):(\d+):(\d+):(\d+)`)

// DetectCrop looks for black bars at a few points and returns the crop that loses no picture
// seen at any of them, as "w:h:x:y". It is empty when there is nothing to remove.
func DetectCrop(ctx context.Context, ffmpeg, path string, m Media) (string, error) {
	picture, ok := m.Video()
	if !ok {
		return "", nil
	}
	left, top, right, bottom := picture.Width, picture.Height, 0, 0
	for _, at := range []float64{0.15, 0.35, 0.55, 0.75} {
		args := append([]string{"-nostdin", "-hide_banner"}, safeInput...)
		args = append(args, "-ss", strconv.FormatFloat(m.Duration*at, 'f', 3, 64), "-i", path,
			"-map", "0:"+itoa(picture.Index), "-frames:v", "60", "-vf", "cropdetect=limit=24:round=2:reset=0", "-f", "null", "-")
		out, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			return "", fmt.Errorf("looking for black bars: %w", err)
		}
		found := cropLine.FindAllStringSubmatch(string(out), -1)
		if len(found) == 0 {
			continue
		}
		var v [4]int
		for i := range v {
			v[i], _ = strconv.Atoi(found[len(found)-1][i+1])
		}
		if v[0] <= 0 || v[1] <= 0 {
			continue
		}
		left, top = min(left, v[2]), min(top, v[3])
		right, bottom = max(right, v[2]+v[0]), max(bottom, v[3]+v[1])
	}
	w, h := right-left, bottom-top
	// Nothing found, or a handful of pixels that are not worth re-framing for.
	if w <= 0 || h <= 0 || (picture.Width-w < 8 && picture.Height-h < 8) {
		return "", nil
	}
	return fmt.Sprintf("%d:%d:%d:%d", w, h, left, top), nil
}

var ffmetadataEscape = strings.NewReplacer(`\`, `\\`, "=", `\=`, ";", `\;`, "#", `\#`, "\n", "\\\n")

// OggCover writes an ffmetadata file carrying the file's cover art, which Ogg and Opus store as a
// tag. It reports false for a picture of a kind that cannot be carried.
func OggCover(ctx context.Context, ffmpeg, path string, cover Stream, dst string) (bool, error) {
	mime := map[string]string{"mjpeg": "image/jpeg", "png": "image/png"}[cover.Codec]
	if mime == "" {
		return false, nil
	}
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error"}, safeInput...)
	args = append(args, "-i", path, "-map", "0:"+itoa(cover.Index), "-c", "copy", "-frames:v", "1", "-f", "image2pipe", "-")
	picture, err := exec.CommandContext(ctx, ffmpeg, args...).Output()
	if err != nil {
		return false, fmt.Errorf("reading the cover art: %w", err)
	}
	if len(picture) == 0 {
		return false, errors.New("the cover art is empty")
	}
	// A FLAC picture block: type, MIME type, description, four dimensions, then the image.
	block := binary.BigEndian.AppendUint32(nil, 3)
	block = binary.BigEndian.AppendUint32(block, uint32(len(mime)))
	block = append(block, mime...)
	for _, n := range []int{0, cover.Width, cover.Height, 0, 0, len(picture)} {
		block = binary.BigEndian.AppendUint32(block, uint32(n))
	}
	block = append(block, picture...)
	meta := ";FFMETADATA1\nMETADATA_BLOCK_PICTURE=" + ffmetadataEscape.Replace(base64.StdEncoding.EncodeToString(block)) + "\n"
	return true, os.WriteFile(dst, []byte(meta), 0o600)
}

// Still saves one frame as a picture. HDR is tone-mapped so that it looks right on an
// ordinary screen.
func Still(in string, at float64, filters []string, hdr bool, out string) []string {
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error"}, safeInput...)
	args = append(args, "-ss", strconv.FormatFloat(max(at, 0), 'f', 3, 64), "-i", in)
	if hdr {
		filters = append(filters, toneMap...)
	}
	if len(filters) > 0 {
		args = append(args, "-vf", strings.Join(filters, ","))
	}
	return append(args, "-map", "0:v:0", "-frames:v", "1", out, "-y")
}
