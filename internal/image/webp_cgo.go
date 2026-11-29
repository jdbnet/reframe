// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package image

import (
	"image"
	"io"

	"github.com/chai2010/webp"
)

func encodeWebP(w io.Writer, img image.Image, quality int) error {
	q := float32(quality)
	if q <= 0 || q > 100 {
		q = 90
	}
	return webp.Encode(w, img, &webp.Options{Lossless: false, Quality: q})
}
