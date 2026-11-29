// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jdbnet/reframe/internal/model"
)

// Destination builds the final path. Directory mode keeps the path relative to root.
func Destination(source, root, outputDir, mode, newExt string) (string, error) {
	source = filepath.Clean(source)
	base := filepath.Base(source)
	if newExt != "" {
		if !strings.HasPrefix(newExt, ".") {
			newExt = "." + newExt
		}
		base = strings.TrimSuffix(base, filepath.Ext(base)) + newExt
	}
	if mode == model.ModeOverwrite || outputDir == "" {
		return filepath.Join(filepath.Dir(source), base), nil
	}
	rel := base
	if root != "" {
		r, err := filepath.Rel(filepath.Clean(root), source)
		if err == nil && r != "." && !strings.HasPrefix(r, "..") {
			dir := filepath.Dir(r)
			if dir == "." {
				rel = base
			} else {
				rel = filepath.Join(dir, base)
			}
		}
	}
	return filepath.Join(outputDir, rel), nil
}

// Publish moves a finished temp file into place.
// Overwrite with a different path removes the original after the new file is in place.
func Publish(tempPath, dest, source, mode string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Rename(tempPath, dest); err != nil {
		if err := copyFile(tempPath, dest); err != nil {
			return err
		}
		_ = os.Remove(tempPath)
	}
	if mode == model.ModeOverwrite && filepath.Clean(dest) != filepath.Clean(source) {
		if err := os.Remove(source); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove original: %w", err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// RequireOneOffConfirm rejects an overwrite enqueue that was not confirmed.
func RequireOneOffConfirm(mode string, confirm bool) error {
	if mode == model.ModeOverwrite && !confirm {
		return fmt.Errorf("overwrite requires confirmation")
	}
	return nil
}

// RequireWatchConfirm rejects a create, or a switch into overwrite, that was not confirmed.
// An update that stays in overwrite does not ask again.
func RequireWatchConfirm(previousMode string, exists bool, nextMode string, confirm bool) error {
	switching := nextMode == model.ModeOverwrite && (!exists || previousMode != model.ModeOverwrite)
	if switching && !confirm {
		return fmt.Errorf("overwrite requires confirmation")
	}
	return nil
}
