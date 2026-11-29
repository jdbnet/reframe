// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	stdimage "image"

	"github.com/disintegration/imaging"

	"github.com/jdbnet/reframe/internal/model"
)

// Apply decodes, optionally resizes, and writes the image.
// A matching file returns skipped without writing.
func Apply(srcPath, dstPath string, sec model.ImageSection) (skipped bool, detail string, err error) {
	img, format, err := DecodeFile(srcPath)
	if err != nil {
		return false, "", err
	}
	bounds := img.Bounds()
	skip, reason := ShouldSkip(string(format), bounds.Dx(), bounds.Dy(), Target{
		Format:         sec.Format,
		Width:          sec.Width,
		Height:         sec.Height,
		FitMode:        sec.FitMode,
		PreserveAspect: sec.PreserveAspect,
	})
	if skip {
		return true, reason, nil
	}
	resized := resize(img, sec)
	outFmt := format
	if sec.Format != "" {
		parsed, ok := ParseFormat(sec.Format)
		if !ok {
			return false, "", errInvalidFormat(sec.Format)
		}
		outFmt = parsed
	}
	opts := DefaultEncodeOptions()
	if sec.Quality > 0 {
		opts.JPEGQuality = sec.Quality
	}
	if err := EncodeFile(dstPath, resized, outFmt, opts); err != nil {
		return false, "", err
	}
	return false, "", nil
}

func resize(img stdimage.Image, sec model.ImageSection) stdimage.Image {
	w, h := sec.Width, sec.Height
	if w <= 0 && h <= 0 {
		return img
	}
	fit := sec.FitMode
	if fit == "" {
		fit = "fit"
	}
	switch {
	case fit == "exact" && w > 0 && h > 0:
		return imaging.Resize(img, w, h, imaging.Lanczos)
	case w > 0 && h > 0 && sec.PreserveAspect:
		return imaging.Fit(img, w, h, imaging.Lanczos)
	case w > 0 && h > 0:
		return imaging.Resize(img, w, h, imaging.Lanczos)
	case w > 0:
		return imaging.Resize(img, w, 0, imaging.Lanczos)
	default:
		return imaging.Resize(img, 0, h, imaging.Lanczos)
	}
}

type formatError string

func (e formatError) Error() string { return string(e) }

func errInvalidFormat(s string) error {
	return formatError("unknown image format " + s)
}
