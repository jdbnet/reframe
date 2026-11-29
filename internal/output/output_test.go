// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/model"
)

func TestDirectoryKeepsSourceAndRelativePath(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "in", "nested")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(srcDir, "photo.png")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest, err := Destination(src, filepath.Join(root, "in"), filepath.Join(root, "out"), model.ModeDirectory, ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "out", "nested", "photo.jpg")
	if dest != want {
		t.Fatalf("dest %s", dest)
	}
	temp := filepath.Join(t.TempDir(), "temp.jpg")
	if err := os.WriteFile(temp, []byte("encoded"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Publish(temp, dest, src, model.ModeDirectory); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(src); string(b) != "source" {
		t.Fatalf("source changed: %s", b)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "encoded" {
		t.Fatalf("dest %v %s", err, b)
	}
}

func TestOverwriteExtensionRemovesOriginal(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest, err := Destination(src, dir, "", model.ModeOverwrite, ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(t.TempDir(), "temp.jpg")
	if err := os.WriteFile(temp, []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Publish(temp, dest, src, model.ModeOverwrite); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("original still present: %v", err)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "jpeg" {
		t.Fatalf("new file %v %s", err, b)
	}
}

func TestOneOffConfirm(t *testing.T) {
	if err := RequireOneOffConfirm(model.ModeOverwrite, false); err == nil {
		t.Fatal("expected confirmation error")
	}
	if err := RequireOneOffConfirm(model.ModeDirectory, false); err != nil {
		t.Fatal(err)
	}
}
