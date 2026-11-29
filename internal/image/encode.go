// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"fmt"
	"image"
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
			icons = append(icons, imaging.Resize(img, size, size, imaging.Lanczos))
		}
		err = ico.EncodeAll(f, icons)
	default:
		return fmt.Errorf("encode not implemented for %s", format)
	}
	return err
}
