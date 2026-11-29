// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !cgo

package image

import (
	"fmt"
	"image"
	"io"
)

func encodeWebP(_ io.Writer, _ image.Image, _ int) error {
	return fmt.Errorf("webp encoding is not available in this build (CGO disabled)")
}
