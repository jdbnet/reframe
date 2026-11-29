// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build server

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvOverridesYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reframe.yaml")
	if err := os.WriteFile(path, []byte("puid: 1000\npgid: 1000\nencoder:\n  workers: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PUID", "1500")
	t.Setenv("REFRAME_ENCODER_WORKERS", "99")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PUID != 1500 || cfg.PGID != 1000 {
		t.Fatalf("ids %d %d", cfg.PUID, cfg.PGID)
	}
	if cfg.Encoder.Workers != 16 {
		t.Fatalf("workers %d", cfg.Encoder.Workers)
	}
	if cfg.Database.Driver != "sqlite" {
		t.Fatal(cfg.Database.Driver)
	}
}
