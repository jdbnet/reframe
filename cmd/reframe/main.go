// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"

	"github.com/jdbnet/reframe/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func usage() {
	os.Stderr.WriteString("Reframe " + version.Version + "\n\nUsage:\n  reframe serve [--config reframe.yaml]\n")
}
