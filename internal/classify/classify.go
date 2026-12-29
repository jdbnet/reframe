// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package classify

import (
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
)

var videoExt = map[string]struct{}{
	".mkv": {}, ".mp4": {}, ".avi": {}, ".mov": {}, ".webm": {}, ".m4v": {},
	".ts": {}, ".wmv": {}, ".flv": {}, ".mpeg": {}, ".mpg": {}, ".m2ts": {},
}

var audioExt = map[string]struct{}{
	".mp3": {}, ".m4a": {}, ".aac": {}, ".flac": {}, ".wav": {}, ".ogg": {},
	".opus": {}, ".wma": {}, ".aiff": {}, ".aif": {},
}

var ignoredExt = map[string]struct{}{
	".tmp": {}, ".temp": {}, ".part": {}, ".partial": {}, ".crdownload": {},
	".download": {}, ".filepart": {}, ".!qb": {}, ".!ut": {}, ".bak": {}, ".swp": {},
}

// IgnoredName reports dotfiles and partial-download extensions.
func IgnoredName(path string) bool {
	base := filepath.Base(path)
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") {
		return true
	}
	_, ok := ignoredExt[strings.ToLower(filepath.Ext(base))]
	return ok
}

// Kind classifies a file as image, audio, video, or empty.
// Image magic wins. Then the extension. Then ffprobe, when one is given.
func Kind(path, ffprobe string) string {
	if format, err := image.SniffFormat(path); err == nil && format != "" {
		return model.KindImage
	}
	ext := strings.ToLower(filepath.Ext(path))
	if _, ok := videoExt[ext]; ok {
		return model.KindVideo
	}
	if _, ok := audioExt[ext]; ok {
		return model.KindAudio
	}
	if ffprobe == "" {
		return ""
	}
	if hasStream(ffprobe, path, "v:0") {
		return model.KindVideo
	}
	if hasStream(ffprobe, path, "a:0") {
		return model.KindAudio
	}
	return ""
}

func hasStream(ffprobe, path, stream string) bool {
	cmd := exec.Command(ffprobe, "-v", "error", "-protocol_whitelist", "file,crypto,data", "-select_streams", stream, "-show_entries", "stream=index", "-of", "csv=p=0", path)
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

// MediaName reports whether the file is named like something Reframe can convert.
func MediaName(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if _, ok := image.ParseFormat(ext); ok {
		return true
	}
	_, video := videoExt[ext]
	_, audio := audioExt[ext]
	return video || audio
}
