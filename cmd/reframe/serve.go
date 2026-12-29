// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !desktop

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jdbnet/reframe/internal/app"
	"github.com/jdbnet/reframe/internal/cli"
	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/version"
)

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			fmt.Print(cli.Usage)
			return nil
		case "worker", "queue", "presets", "status":
			// These talk to a server elsewhere, so none of this machine's settings are loaded.
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			// A second interrupt quits at once.
			context.AfterFunc(ctx, stop)
			return cli.Run(ctx, args[0], args[1:], os.Stdout)
		}
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "serve") {
		return errors.New("unknown command; see reframe help")
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	a, err := app.Start(c, nil)
	if err != nil {
		return err
	}
	defer a.Close()

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", c.Port),
		Handler:           a.Handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	failed := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr, "version", version.Version, "database", c.DBDriver)
		failed <- srv.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Ends the event streams, which would otherwise hold the shutdown open.
	a.Close()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	return nil
}
