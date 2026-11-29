// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !server

package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jdbnet/reframe/internal/app"
	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/paths"
)

func run(args []string) int {
	if len(args) > 0 && args[0] == "serve" {
		fmt.Fprintln(os.Stderr, "this build has no server command")
		return 2
	}
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "this build opens the desktop window and has no server command")
		return 2
	}
	data, err := paths.DataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cache, err := paths.CacheDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	gdb, err := db.OpenSQLite(filepath.Join(data, "reframe.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	running, err := app.Start(app.Options{
		Mode: "desktop", DB: gdb, Listen: "127.0.0.1:0", Token: hex.EncodeToString(buf),
		TempDir: cache, FFmpegPath: "ffmpeg", Workers: 1, MinFreeGB: 5,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer running.Close()

	dialogs := &Dialogs{}
	shell := application.New(application.Options{
		Name:        "Reframe",
		Description: "Convert images, audio, and video",
		Services:    []application.Service{application.NewService(dialogs)},
		OnShutdown:  func() { running.Close() },
	})
	shell.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Reframe", Width: 1280, Height: 800, MinWidth: 900, MinHeight: 600,
		URL:              running.URL + "/?token=" + running.Server.Token,
		BackgroundColour: application.NewRGB(9, 9, 11),
	})
	if err := shell.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
