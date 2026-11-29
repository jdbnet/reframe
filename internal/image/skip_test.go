// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import "testing"

func TestShouldSkipImage(t *testing.T) {
	cases := []struct {
		name   string
		format string
		w, h   int
		target Target
		skip   bool
	}{
		{"fit inside", "jpeg", 80, 40, Target{Width: 100, Height: 100, FitMode: "fit", PreserveAspect: true}, true},
		{"exact equal", "png", 100, 50, Target{Width: 100, Height: 50, FitMode: "exact"}, true},
		{"stretch inside box", "png", 80, 40, Target{Width: 100, Height: 100, FitMode: "fit", PreserveAspect: false}, false},
		{"different format", "png", 100, 100, Target{Format: "jpeg", Width: 100, Height: 100, FitMode: "exact"}, false},
		{"larger than box", "jpeg", 200, 100, Target{Width: 100, Height: 100, FitMode: "fit", PreserveAspect: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			skip, _ := ShouldSkip(tc.format, tc.w, tc.h, tc.target)
			if skip != tc.skip {
				t.Fatalf("skip=%v want %v", skip, tc.skip)
			}
		})
	}
}
