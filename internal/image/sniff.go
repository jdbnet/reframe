// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"bytes"
	"os"
	"path/filepath"
)

func SniffFormat(path string) (Format, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	buf := make([]byte, 64)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return "", err
	}
	buf = buf[:n]

	if len(buf) >= 8 && bytes.Equal(buf[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) || (len(buf) >= 4 && bytes.Equal(buf[:4], []byte{0x89, 0x50, 0x4E, 0x47})) {
		return FormatPNG, nil
	}
	if len(buf) >= 3 && bytes.Equal(buf[:3], []byte{0xFF, 0xD8, 0xFF}) {
		return FormatJPEG, nil
	}
	if len(buf) >= 6 && (bytes.Equal(buf[:6], []byte("GIF87a")) || bytes.Equal(buf[:6], []byte("GIF89a"))) {
		return FormatGIF, nil
	}
	if len(buf) >= 12 && bytes.Equal(buf[:4], []byte("RIFF")) && bytes.Equal(buf[8:12], []byte("WEBP")) {
		return FormatWebP, nil
	}
	if len(buf) >= 2 && bytes.Equal(buf[:2], []byte("BM")) {
		return FormatBMP, nil
	}
	if len(buf) >= 4 && bytes.Equal(buf[:4], []byte{0x00, 0x00, 0x01, 0x00}) {
		return FormatICO, nil
	}
	if format, ok := sniffHeif(buf); ok {
		return format, nil
	}
	if extFmt, ok := ParseFormat(filepath.Ext(path)); ok {
		return extFmt, nil
	}
	return "", os.ErrInvalid
}
