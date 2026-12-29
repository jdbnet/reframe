// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/disintegration/imaging"
	ico "github.com/sergeymakinen/go-ico"
	"golang.org/x/image/bmp"
)

type EncodeOptions struct {
	JPEGQuality int
	ICOSizes    []int
}

func DefaultEncodeOptions() EncodeOptions {
	return EncodeOptions{JPEGQuality: 90, ICOSizes: []int{16, 32, 48, 256}}
}

func EncodeFile(path string, img image.Image, format Format, opts EncodeOptions) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	// JPEG and BMP have no transparency; without this it comes out black.
	if format == FormatJPEG || format == FormatBMP {
		white := imaging.New(img.Bounds().Dx(), img.Bounds().Dy(), color.White)
		img = imaging.Overlay(white, img, image.Point{}, 1)
	}

	switch format {
	case FormatPNG:
		err = png.Encode(f, img)
	case FormatJPEG:
		q := opts.JPEGQuality
		if q <= 0 || q > 100 {
			q = 90
		}
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: q})
	case FormatGIF:
		err = gif.Encode(f, img, nil)
	case FormatWebP:
		err = encodeWebP(f, img, opts.JPEGQuality)
	case FormatBMP:
		err = bmp.Encode(f, img)
	case FormatICO:
		sizes := opts.ICOSizes
		if len(sizes) == 0 {
			sizes = DefaultEncodeOptions().ICOSizes
		}
		icons := make([]image.Image, 0, len(sizes))
		for _, size := range sizes {
			// Pad rather than stretch a picture that is not square.
			fitted := imaging.Fit(img, size, size, imaging.Lanczos)
			icons = append(icons, imaging.PasteCenter(imaging.New(size, size, color.Transparent), fitted))
		}
		err = ico.EncodeAll(f, icons)
	default:
		return fmt.Errorf("encode not implemented for %s", format)
	}
	return errors.Join(err, f.Close())
}
