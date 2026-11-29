// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"

	ico "github.com/sergeymakinen/go-ico"
	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"
)

func DecodeFile(path string) (image.Image, Format, error) {
	format, err := SniffFormat(path)
	if err != nil {
		return nil, "", fmt.Errorf("not a supported image: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()

	var img image.Image
	switch format {
	case FormatPNG, FormatJPEG, FormatGIF:
		img, _, err = image.Decode(f)
	case FormatWebP:
		img, err = webp.Decode(f)
	case FormatBMP:
		img, err = bmp.Decode(f)
	case FormatICO:
		img, err = ico.Decode(f)
	default:
		return nil, "", fmt.Errorf("decode not implemented for %s", format)
	}
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}
