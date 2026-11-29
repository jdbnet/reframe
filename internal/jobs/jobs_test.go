// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package jobs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/model"
)

func TestWatchSettingsSnapshotAndIgnore(t *testing.T) {
	root := t.TempDir()
	gdb, err := db.OpenSQLite(filepath.Join(root, "reframe.db"))
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	for _, p := range []string{a, b, filepath.Join(a, "out"), filepath.Join(a, "in"), filepath.Join(b, "in")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	folderA := db.WatchFolder{
		Path: a, Enabled: true, OutputMode: model.ModeDirectory, OutputDir: filepath.Join(a, "out"),
		Image: model.ImageSection{Enabled: true, Format: "jpeg", Width: 100, Height: 100, FitMode: "fit", PreserveAspect: true},
		Video: model.VideoSection{Enabled: true, CRF: "22", VideoCodec: "libx265"},
	}
	folderB := db.WatchFolder{
		Path: b, Enabled: false, OutputMode: model.ModeDirectory,
		Audio: model.AudioSection{Enabled: true, Codec: "flac"},
	}
	savedA, err := SaveFolder(gdb, folderA, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveFolder(gdb, folderB, false); err != nil {
		t.Fatal(err)
	}
	var rows []db.WatchFolder
	if err := gdb.Order("path").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Image.Format != "jpeg" || rows[1].Audio.Codec != "flac" || rows[1].Enabled {
		t.Fatalf("folders %#v", rows)
	}

	inside := filepath.Join(a, "in", "photo.png")
	underOut := filepath.Join(a, "out", "done.png")
	write(inside)
	write(underOut)
	if ok, err := AcceptWatchFile(gdb, savedA, inside, false, func(string) (bool, string) { return false, "" }); err != nil || !ok {
		t.Fatalf("source %v %v", ok, err)
	}
	if ok, err := AcceptWatchFile(gdb, savedA, underOut, false, func(string) (bool, string) { return false, "" }); err != nil || ok {
		t.Fatalf("output tree should be ignored: %v %v", ok, err)
	}

	var queued db.Job
	if err := gdb.Where("source_path = ?", inside).First(&queued).Error; err != nil {
		t.Fatal(err)
	}
	snap, err := queued.Sections()
	if err != nil {
		t.Fatal(err)
	}
	savedA.Video.CRF = "28"
	if _, err := SaveFolder(gdb, savedA, false); err != nil {
		t.Fatal(err)
	}
	var again db.Job
	if err := gdb.First(&again, queued.ID).Error; err != nil {
		t.Fatal(err)
	}
	got, _ := again.Sections()
	if got.Video.CRF != snap.Video.CRF || got.Video.CRF == "28" {
		t.Fatalf("snapshot changed to %s", got.Video.CRF)
	}

	txt := filepath.Join(a, "in", "note.txt")
	write(txt)
	if ok, err := AcceptWatchFile(gdb, savedA, txt, false, nil); err != nil || ok {
		t.Fatalf("unknown type %v %v", ok, err)
	}
	audioOnly := savedA
	audioOnly.Image.Enabled = false
	audioOnly.Video.Enabled = false
	audioOnly.Audio.Enabled = true
	png := filepath.Join(a, "in", "other.png")
	write(png)
	if ok, err := AcceptWatchFile(gdb, audioOnly, png, false, nil); err != nil || ok {
		t.Fatalf("disabled section %v %v", ok, err)
	}

	disabled := folderB
	disabled.ID = rows[1].ID
	disabled.Enabled = false
	song := filepath.Join(b, "in", "song.mp3")
	write(song)
	if _, err := AcceptWatchFile(gdb, disabled, song, false, nil); err == nil {
		t.Fatal("disabled folder should be refused")
	}
	var n int64
	gdb.Model(&db.Job{}).Where("source_path = ?", song).Count(&n)
	if n != 0 {
		t.Fatal("disabled folder queued a file")
	}
}

func TestOutputDirLayouts(t *testing.T) {
	root := t.TempDir()
	gdb, err := db.OpenSQLite(filepath.Join(root, "reframe.db"))
	if err != nil {
		t.Fatal(err)
	}
	watch := filepath.Join(root, "watch")
	outside := filepath.Join(root, "outside")
	os.MkdirAll(filepath.Join(watch, "in"), 0o755)
	os.MkdirAll(outside, 0o755)
	src := filepath.Join(watch, "in", "photo.png")
	os.WriteFile(src, []byte("x"), 0o644)
	produced := filepath.Join(watch, "in", "photo.jpg")
	os.WriteFile(produced, []byte("y"), 0o644)

	same := db.WatchFolder{Path: watch, Enabled: true, OutputMode: model.ModeOverwrite, OutputDir: watch, Image: model.ImageSection{Enabled: true, Format: "jpeg"}}
	saved, err := SaveFolder(gdb, same, true)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := AcceptWatchFile(gdb, saved, src, false, func(string) (bool, string) { return false, "" }); err != nil || !ok {
		t.Fatalf("source in watch used as output dir: %v %v", ok, err)
	}
	if err := gdb.Model(&db.Job{}).Where("source_path = ?", src).Update("output_path", produced).Error; err != nil {
		t.Fatal(err)
	}
	if ok, err := AcceptWatchFile(gdb, saved, produced, false, func(string) (bool, string) { return false, "" }); err != nil || ok {
		t.Fatalf("recorded output should be ignored: %v %v", ok, err)
	}

	outFolder := db.WatchFolder{Path: watch, Enabled: true, OutputMode: model.ModeDirectory, OutputDir: outside, Image: model.ImageSection{Enabled: true, Format: "jpeg"}}
	outFolder.ID = saved.ID
	if _, err := SaveFolder(gdb, outFolder, false); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(watch, "in", "second.png")
	os.WriteFile(other, []byte("z"), 0o644)
	if ok, err := AcceptWatchFile(gdb, outFolder, other, false, func(string) (bool, string) { return false, "" }); err != nil || !ok {
		t.Fatalf("outside output dir should still queue sources: %v %v", ok, err)
	}
}

func TestOverwriteConfirmation(t *testing.T) {
	dir := t.TempDir()
	gdb, err := db.OpenSQLite(filepath.Join(dir, "reframe.db"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sections := model.Sections{Image: model.ImageSection{Enabled: true, Format: "jpeg"}}
	if _, err := EnqueuePaths(gdb, []string{src}, model.ModeOverwrite, "", sections, false); err == nil {
		t.Fatal("one-off overwrite should require confirmation")
	}
	var jobs int64
	gdb.Model(&db.Job{}).Count(&jobs)
	if jobs != 0 {
		t.Fatal("queue should stay empty")
	}
	folder := db.WatchFolder{Path: filepath.Join(dir, "watch"), Enabled: true, OutputMode: model.ModeOverwrite, Image: sections.Image}
	if err := os.MkdirAll(folder.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveFolder(gdb, folder, false); err == nil {
		t.Fatal("creating an overwrite watch should require confirmation")
	}
	var folders int64
	gdb.Model(&db.WatchFolder{}).Count(&folders)
	if folders != 0 {
		t.Fatal("folder row should not be written")
	}
	saved, err := SaveFolder(gdb, folder, true)
	if err != nil {
		t.Fatal(err)
	}
	saved.OutputMode = model.ModeDirectory
	if _, err := SaveFolder(gdb, saved, false); err != nil {
		t.Fatal(err)
	}
	saved.OutputMode = model.ModeOverwrite
	if _, err := SaveFolder(gdb, saved, false); err == nil {
		t.Fatal("switching to overwrite should require confirmation")
	}
	var still db.WatchFolder
	if err := gdb.First(&still, saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if still.OutputMode != model.ModeDirectory {
		t.Fatalf("mode changed to %s", still.OutputMode)
	}
	saved.OutputMode = model.ModeOverwrite
	saved.Video.CRF = "18"
	confirmed, err := SaveFolder(gdb, saved, true)
	if err != nil {
		t.Fatal(err)
	}
	confirmed.Video.CRF = "30"
	if _, err := SaveFolder(gdb, confirmed, false); err != nil {
		t.Fatal(err)
	}
	if err := gdb.First(&still, saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if still.OutputMode != model.ModeOverwrite || still.Video.CRF != "30" {
		t.Fatalf("update %#v", still.Video)
	}
}
