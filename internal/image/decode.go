// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"

	"github.com/disintegration/imaging"
	ico "github.com/sergeymakinen/go-ico"
	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"
)

// MaxPixels stops a small file that claims to be enormous from exhausting memory.
const MaxPixels = 100_000_000

type codec struct {
	decode func(io.Reader) (image.Image, error)
	config func(io.Reader) (image.Config, error)
}

var codecs = map[Format]codec{
	FormatPNG:  {png.Decode, png.DecodeConfig},
	FormatJPEG: {jpeg.Decode, jpeg.DecodeConfig},
	FormatGIF:  {gif.Decode, gif.DecodeConfig},
	FormatWebP: {webp.Decode, webp.DecodeConfig},
	FormatBMP:  {bmp.Decode, bmp.DecodeConfig},
	FormatICO:  {ico.Decode, ico.DecodeConfig},
}

// Info reads the format and stored dimensions from the header only.
func Info(path string) (Format, image.Config, error) {
	format, err := SniffFormat(path)
	if err != nil {
		return "", image.Config{}, fmt.Errorf("not a supported image: %w", err)
	}
	// The size of these is only known once unpacked.
	if isHeif(format) {
		return format, image.Config{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", image.Config{}, err
	}
	defer f.Close()
	cfg, err := codecs[format].config(f)
	return format, cfg, err
}

// DecodeFile reads an image the right way up.
func DecodeFile(path string) (image.Image, Format, error) {
	format, cfg, err := Info(path)
	if err != nil {
		return nil, "", err
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, "", fmt.Errorf("image is too large (%dx%d)", cfg.Width, cfg.Height)
	}
	if isHeif(format) {
		png, done, err := unpack(runTool, path)
		if err != nil {
			return nil, "", err
		}
		defer done()
		img, _, err := DecodeFile(png)
		return img, format, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	var img image.Image
	if format == FormatJPEG {
		// Phone photos are stored sideways with a tag saying so; the tag is lost on re-encode.
		img, err = imaging.Decode(f, imaging.AutoOrientation(true))
	} else {
		img, err = codecs[format].decode(f)
	}
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}
