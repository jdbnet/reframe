// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import "fmt"

// Target is the resize and convert request used by ShouldSkip.
type Target struct {
	Format         string
	Width          int
	Height         int
	FitMode        string
	PreserveAspect bool
}

// ShouldSkip reports whether applying target would leave the pixels and the format unchanged.
// A format change never skips. Decode failures are the caller's concern and must not be treated as a skip.
func ShouldSkip(currentFormat string, width, height int, target Target) (bool, string) {
	if target.Format != "" && !SameFormat(currentFormat, target.Format) {
		return false, ""
	}
	fit := target.FitMode
	if fit == "" {
		fit = "fit"
	}
	w, h := target.Width, target.Height
	if w <= 0 && h <= 0 {
		return true, "Already matches"
	}
	if w > 0 && h > 0 {
		if fit == "exact" || !target.PreserveAspect {
			if width == w && height == h {
				return true, "Already target size"
			}
			return false, ""
		}
		if width <= w && height <= h && width > 0 && height > 0 {
			return true, "Already inside box"
		}
		return false, ""
	}
	if w > 0 {
		if width == w {
			return true, fmt.Sprintf("Already %dpx wide", w)
		}
		return false, ""
	}
	if height == h {
		return true, fmt.Sprintf("Already %dpx tall", h)
	}
	return false, ""
}
