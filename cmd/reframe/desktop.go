// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build desktop

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jdbnet/reframe/internal/app"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/paths"
	"github.com/jdbnet/reframe/internal/server"
)

//go:embed build/appicon.png
var icon []byte

func run(args []string) error {
	if len(args) > 0 {
		return errors.New("this build opens the desktop window and takes no commands")
	}
	data, err := paths.DataDir()
	if err != nil {
		return err
	}
	cache, err := paths.CacheDir()
	if err != nil {
		return err
	}
	ffmpeg := os.Getenv("FFMPEG_PATH")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	// The window is the only client, so there is no login; a random token keeps others out.
	c := config.Config{
		DBDriver: config.SQLite, DataDir: data, TempDir: filepath.Join(cache, "tmp"), FFmpegPath: ffmpeg,
		AdminUsername: "desktop", AuthDisabled: true, Desktop: true,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	desktop := &server.Desktop{Token: hex.EncodeToString(buf), Host: listener.Addr().String(), Pick: pick}
	a, err := app.Start(c, desktop)
	if err != nil {
		return err
	}
	defer a.Close()
	srv := &http.Server{Handler: a.Handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(listener) }()
	defer srv.Close()

	shell := application.New(application.Options{
		Name:        "Reframe",
		Icon:        icon,
		Description: "Convert images, audio and video",
		OnShutdown:  a.Close,
	})
	shell.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Reframe", Width: 1280, Height: 800, MinWidth: 900, MinHeight: 600,
		URL:              "http://" + desktop.Host + "/?token=" + desktop.Token,
		BackgroundColour: application.NewRGB(9, 9, 11),
	})
	return shell.Run()
}

// pick opens the system file or folder chooser.
func pick(directory bool) (string, error) {
	current := application.Get()
	if current == nil {
		return "", errors.New("the window is not ready")
	}
	return current.Dialog.OpenFile().
		SetTitle("Choose").
		CanChooseFiles(!directory).
		CanChooseDirectories(directory).
		PromptForSingleSelection()
}
