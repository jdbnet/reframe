// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package watchrule

import (
	"path/filepath"
	"strings"
)

// StrictlyInside reports whether child is a cleaned path under parent and is not parent itself.
func StrictlyInside(parent, child string) bool {
	parent = clean(parent)
	child = clean(child)
	if parent == "" || child == "" || parent == child {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil || rel == "." || rel == "" {
		return false
	}
	return !strings.HasPrefix(rel, "..")
}

// SkipOutputTree is true only when the output directory is a real subdirectory of the watch.
func SkipOutputTree(watch, outputDir, path string) bool {
	if !StrictlyInside(watch, outputDir) {
		return false
	}
	path = clean(path)
	out := clean(outputDir)
	if path == out {
		return true
	}
	return StrictlyInside(out, path)
}

func clean(p string) string {
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}
