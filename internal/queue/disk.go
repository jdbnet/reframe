// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package queue

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const defaultMinFreeBytes = int64(5) * 1024 * 1024 * 1024

var lookupFree = filesystemFree

func filesystemFree(path string) (int64, error) {
	st, err := statfsNearest(path)
	if err != nil {
		return 0, err
	}
	bsize := int64(st.Bsize)
	if st.Frsize > 0 {
		bsize = int64(st.Frsize)
	}
	return int64(st.Bavail) * bsize, nil
}

func statfsNearest(path string) (syscall.Statfs_t, error) {
	var st syscall.Statfs_t
	p := path
	if p == "" {
		p = "."
	}
	for {
		err := syscall.Statfs(p, &st)
		if err == nil {
			return st, nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			return st, err
		}
		p = parent
	}
}

func sameFilesystem(a, b string) bool {
	sa, errA := statfsNearest(a)
	sb, errB := statfsNearest(b)
	if errA != nil || errB != nil {
		return false
	}
	return sa.Fsid == sb.Fsid
}

func tempSpaceNeeded(srcSize, minFree int64) int64 {
	if srcSize < 0 {
		srcSize = 0
	}
	if minFree < 0 {
		minFree = 0
	}
	return srcSize + srcSize + minFree
}

func outputSpaceNeeded(fileSize, minFree int64) int64 {
	if fileSize < 0 {
		fileSize = 0
	}
	if minFree < 0 {
		minFree = 0
	}
	return fileSize + minFree
}

func ensureDiskSpace(path string, need int64, label string) error {
	if need <= 0 {
		return nil
	}
	free, err := lookupFree(path)
	if err != nil {
		return fmt.Errorf("could not check %s filesystem space: %w", label, err)
	}
	if free < need {
		return fmt.Errorf("%s filesystem has %s free, need %s", label, formatBytes(free), formatBytes(need))
	}
	return nil
}

// GuardSpace checks temp and output filesystems before a job writes.
func GuardSpace(tempDir, outDir string, srcSize, minFree int64) error {
	return guardSpace(tempDir, outDir, srcSize, minFree)
}

func guardSpace(tempDir, outDir string, srcSize, minFree int64) error {
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return err
	}
	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
	}
	if err := ensureDiskSpace(tempDir, tempSpaceNeeded(srcSize, minFree), "temp"); err != nil {
		return err
	}
	outNeed := minFree
	if outDir != "" && !sameFilesystem(tempDir, outDir) {
		outNeed = outputSpaceNeeded(srcSize, minFree)
	}
	if outDir == "" {
		return nil
	}
	return ensureDiskSpace(outDir, outNeed, "output")
}

func formatBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
