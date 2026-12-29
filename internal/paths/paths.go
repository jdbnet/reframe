//go:build desktop

// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package paths

import (
	"os"
	"path/filepath"
)

// DataDir is the desktop SQLite directory.
// REFRAME_DATA_DIR wins, then XDG_DATA_HOME/reframe, then ~/.local/share/reframe.
func DataDir() (string, error) {
	if v := os.Getenv("REFRAME_DATA_DIR"); v != "" {
		return v, nil
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "reframe"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "reframe"), nil
}

// CacheDir is the desktop temp directory.
// XDG_CACHE_HOME/reframe, or ~/.cache/reframe.
func CacheDir() (string, error) {
	if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
		return filepath.Join(v, "reframe"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "reframe"), nil
}
