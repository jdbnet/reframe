// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package queue

import (
	"strconv"
	"strings"
	"time"
)

func parseHM(s string) (int, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, strconv.ErrSyntax
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, err
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, strconv.ErrSyntax
	}
	return h*60 + m, nil
}

// WindowOpen is true when the encode window allows work at now.
// An empty window, or equal start and end, is always open.
// The start minute is included and the end minute is excluded. Overnight windows wrap.
func WindowOpen(start, end string, now time.Time) bool {
	start = strings.TrimSpace(start)
	end = strings.TrimSpace(end)
	if start == "" || end == "" || start == end {
		return true
	}
	st, err1 := parseHM(start)
	en, err2 := parseHM(end)
	if err1 != nil || err2 != nil {
		return true
	}
	cur := now.Hour()*60 + now.Minute()
	if st < en {
		return cur >= st && cur < en
	}
	return cur >= st || cur < en
}
