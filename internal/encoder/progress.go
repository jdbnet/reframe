// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"regexp"
	"strconv"
)

var progressTime = regexp.MustCompile(`time=(\d+):(\d+):(\d+(?:\.\d+)?)`)

// ParseProgress returns a percentage from an ffmpeg stderr line.
func ParseProgress(line string, duration float64) (float64, bool) {
	if duration <= 0 {
		return 0, false
	}
	m := progressTime.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	sec, _ := strconv.ParseFloat(m[3], 64)
	cur := float64(h*3600+min*60) + sec
	pct := cur / duration * 100
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct, true
}
