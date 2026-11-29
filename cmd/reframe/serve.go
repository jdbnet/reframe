// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build server

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jdbnet/reframe/internal/app"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/db"
	"github.com/jdbnet/reframe/internal/notify"
)

func run(args []string) int {
	if len(args) == 0 || args[0] != "serve" {
		usage()
		return 2
	}
	configPath := "reframe.yaml"
	for i := 1; i < len(args); i++ {
		if args[i] == "--config" && i+1 < len(args) {
			configPath = args[i+1]
			i++
		} else {
			usage()
			return 2
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	gdb, err := db.Open(cfg.Database.Driver, cfg.Database.Path, cfg.Database.MySQLDSN())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	running, err := app.Start(app.Options{
		Mode: "server", DB: gdb, Listen: config.ListenAddr(cfg),
		AuthUser: cfg.Auth.Username, AuthPass: cfg.Auth.Password, BrowseRoots: cfg.BrowseRoots,
		ReadOnlyEngine: true,
		FFmpegPath:     cfg.Encoder.FFmpegPath, TempDir: cfg.Encoder.TempDir,
		Workers: cfg.Encoder.Workers, Threads: cfg.Encoder.Threads, MinFreeGB: cfg.Encoder.MinFreeGB,
		Notifications: notify.Options{
			Events: cfg.Notifications.Events, WebhookURL: cfg.Notifications.WebhookURL,
			NtfyURL: cfg.Notifications.Ntfy.URL, NtfyToken: cfg.Notifications.Ntfy.Token,
			DiscordURL: cfg.Notifications.Discord.WebhookURL,
			GotifyURL:  cfg.Notifications.Gotify.URL, GotifyToken: cfg.Notifications.Gotify.Token,
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("reframe listening on", running.URL)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	running.Close()
	return 0
}
