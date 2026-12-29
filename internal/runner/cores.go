// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"log/slog"
	"os/exec"
	"runtime"

	"golang.org/x/sys/unix"
)

// startOnCores starts cmd restricted to the first cores CPUs this process may use, or to all of
// them when cores is 0. Every job gets the same set, so together they never use more than that.
//
// The restriction is put on the calling thread, which the child inherits, so it covers the
// encoder's threads from the very first one.
func startOnCores(cmd *exec.Cmd, cores int) error {
	if cores <= 0 {
		return cmd.Start()
	}
	runtime.LockOSThread()
	var old unix.CPUSet
	if err := unix.SchedGetaffinity(0, &old); err != nil || cores >= old.Count() {
		runtime.UnlockOSThread()
		return cmd.Start()
	}
	var limited unix.CPUSet
	for cpu, chosen := 0, 0; chosen < cores; cpu++ {
		if old.IsSet(cpu) {
			limited.Set(cpu)
			chosen++
		}
	}
	if err := unix.SchedSetaffinity(0, &limited); err != nil {
		slog.Warn("could not limit CPU cores", "err", err)
	}
	err := cmd.Start()
	// A thread that cannot be restored stays locked, so Go throws it away instead of reusing it.
	if restore := unix.SchedSetaffinity(0, &old); restore == nil {
		runtime.UnlockOSThread()
	}
	return err
}
