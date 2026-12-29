// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package runner

import (
	"strings"
	"testing"
)

func TestTempSpaceNeeded(t *testing.T) {
	const gib = int64(1024 * 1024 * 1024)
	if got := tempSpaceNeeded(50*gib, 5*gib); got != 105*gib {
		t.Fatalf("need %d", got)
	}
}

func TestEnsureDiskSpaceRejects(t *testing.T) {
	const gib = int64(1024 * 1024 * 1024)
	prev := lookupFree
	lookupFree = func(string) (int64, error) { return 2 * gib, nil }
	t.Cleanup(func() { lookupFree = prev })
	err := ensureDiskSpace("/tmp/reframe", tempSpaceNeeded(50*gib, 5*gib), "temp")
	if err == nil || !strings.Contains(err.Error(), "temp filesystem") {
		t.Fatal(err)
	}
}
