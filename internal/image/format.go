// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"image/color"
	"strings"
)

type Format string

const (
	FormatPNG  Format = "png"
	FormatJPEG Format = "jpeg"
	FormatGIF  Format = "gif"
	FormatWebP Format = "webp"
	FormatBMP  Format = "bmp"
	FormatICO  Format = "ico"
	FormatHEIC Format = "heic"
	FormatAVIF Format = "avif"
)

func ParseFormat(s string) (Format, bool) {
	switch strings.ToLower(strings.TrimSpace(strings.TrimPrefix(s, "."))) {
	case "png":
		return FormatPNG, true
	case "jpg", "jpeg":
		return FormatJPEG, true
	case "gif":
		return FormatGIF, true
	case "webp":
		return FormatWebP, true
	case "bmp":
		return FormatBMP, true
	case "ico":
		return FormatICO, true
	case "heic", "heif":
		return FormatHEIC, true
	case "avif":
		return FormatAVIF, true
	default:
		return "", false
	}
}

func (f Format) Extension() string {
	if f == FormatJPEG {
		return ".jpg"
	}
	if f == "" {
		return ""
	}
	return "." + string(f)
}

func SameFormat(a, b string) bool {
	fa, oka := ParseFormat(a)
	fb, okb := ParseFormat(b)
	return oka && okb && fa == fb
}

// Grey is the backdrop for previews of transparent images.
var Grey = color.Gray{Y: 0x80}
