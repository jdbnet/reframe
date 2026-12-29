// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"fmt"
	"strconv"
	"strings"
)

// Plan is one ffmpeg run. Every value in it comes from a fixed list or a checked number, never
// from free text, so settings cannot name another file.
type Plan struct {
	Args []string
	// Notes are things the output will be missing or that were changed to make it work.
	Notes []string
}

func (p *Plan) add(args ...string)        { p.Args = append(p.Args, args...) }
func (p *Plan) note(n string)             { p.Notes = append(p.Notes, n) }
func (p *Plan) Note() string              { return strings.Join(p.Notes, "; ") }
func itoa(n int) string                   { return strconv.Itoa(n) }
func specifier(kind string, i int) string { return fmt.Sprintf("%s:%d", kind, i) }

// inputArgs keeps ffmpeg's output to warnings plus the progress line.
func inputArgs() []string {
	return append([]string{"-nostdin", "-hide_banner", "-loglevel", "warning", "-stats"}, safeInput...)
}

// Trim is the part of the file to keep, in seconds. A zero End means the end of the file.
type Trim struct{ Start, End float64 }

// Length is how long the output should be.
func (t Trim) Length(duration float64) float64 {
	end := duration
	if t.End > 0 && t.End < end {
		end = t.End
	}
	return max(end-t.Start, 0)
}

func (t Trim) seek() []string {
	var args []string
	if t.Start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(t.Start, 'f', 3, 64))
	}
	if t.End > 0 {
		args = append(args, "-to", strconv.FormatFloat(t.End, 'f', 3, 64))
	}
	return args
}

const loudnorm = "loudnorm=I=-16:TP=-1.5:LRA=11"
