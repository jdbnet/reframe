// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

// Package output puts finished files in place without destroying anything by accident.
package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jdbnet/reframe/internal/model"
)

// Destination builds the intended path. Directory mode keeps the path relative to root.
func Destination(source, root, outputDir, mode, newExt string) (string, error) {
	source = filepath.Clean(source)
	base := filepath.Base(source)
	if newExt != "" {
		base = strings.TrimSuffix(base, filepath.Ext(base)) + newExt
	}
	if mode == model.ModeOverwrite {
		return filepath.Join(filepath.Dir(source), base), nil
	}
	if outputDir == "" {
		return "", errors.New("choose an output folder")
	}
	if root != "" {
		if rel, err := filepath.Rel(filepath.Clean(root), source); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.Join(outputDir, filepath.Dir(rel), base), nil
		}
	}
	return filepath.Join(outputDir, base), nil
}

// Publish moves a finished temp file into place and returns where it ended up.
//
// The file is staged next to its destination first, so a crash or a full disk never leaves a
// half-written file under a real name. The only file ever replaced is the source in overwrite
// mode; any other clash gets a numbered name.
func Publish(temp, dest, source, mode string) (string, error) {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	staged, err := os.CreateTemp(dir, ".reframe-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(staged.Name())
	in, err := os.Open(temp)
	if err != nil {
		staged.Close()
		return "", err
	}
	defer in.Close()
	perm := fs.FileMode(0o644)
	if info, err := os.Stat(source); err == nil {
		perm = info.Mode().Perm()
	}
	_, err = io.Copy(staged, in)
	err = errors.Join(err, staged.Chmod(perm), staged.Sync(), staged.Close())
	if err != nil {
		return "", err
	}

	if mode == model.ModeOverwrite && filepath.Clean(dest) == filepath.Clean(source) {
		return dest, os.Rename(staged.Name(), dest)
	}
	final, err := claim(staged.Name(), dest)
	if err != nil {
		return "", err
	}
	if mode == model.ModeOverwrite {
		if err := os.Remove(source); err != nil && !errors.Is(err, os.ErrNotExist) {
			return final, fmt.Errorf("remove original: %w", err)
		}
	}
	return final, nil
}

// claim gives staged the name dest, or "name (2)" and so on if that is taken.
func claim(staged, dest string) (string, error) {
	ext := filepath.Ext(dest)
	stem := strings.TrimSuffix(dest, ext)
	for n := 1; n < 1000; n++ {
		candidate := dest
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		err := os.Link(staged, candidate)
		if err == nil {
			return candidate, nil
		}
		if errors.Is(err, os.ErrExist) {
			continue
		}
		// Some network filesystems have no hard links.
		if _, serr := os.Lstat(candidate); errors.Is(serr, os.ErrNotExist) {
			return candidate, os.Rename(staged, candidate)
		}
	}
	return "", fmt.Errorf("no free name for %s", filepath.Base(dest))
}
