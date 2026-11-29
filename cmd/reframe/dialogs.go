// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !server

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Dialogs exposes native file and folder pickers to the window.
type Dialogs struct{}

func (d *Dialogs) OpenFile() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errNoShell
	}
	return app.Dialog.OpenFile().
		SetTitle("Open file").
		AddFilter("Media", "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.bmp;*.ico;*.mkv;*.mp4;*.avi;*.mov;*.webm;*.mp3;*.m4a;*.flac;*.wav;*.ogg;*.opus").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
}

func (d *Dialogs) OpenFolder() (string, error) {
	return pickDirectory("Open folder")
}

func (d *Dialogs) PickDirectory() (string, error) {
	return pickDirectory("Choose folder")
}

func pickDirectory(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errNoShell
	}
	return app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
}

var errNoShell = errString("desktop shell not ready")

type errString string

func (e errString) Error() string { return string(e) }
