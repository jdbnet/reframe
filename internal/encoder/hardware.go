// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Hardware is a graphics encoder that works on this machine.
type Hardware struct {
	Backend string `json:"backend"`
	Name    string `json:"name"`
	// Codecs are the software codec names it can stand in for.
	Codecs []string `json:"codecs"`
	Device string   `json:"-"`
}

// Detector finds graphics encoders by trying them, since a build of ffmpeg lists encoders that
// the machine cannot run.
type Detector struct {
	FFmpeg string
	once   sync.Once
	found  []Hardware
}

// Available lists what works, best first. The first call takes a few seconds.
func (d *Detector) Available() []Hardware {
	d.once.Do(func() { d.found = detect(d.FFmpeg) })
	return d.found
}

// Pick returns the encoder to use for a choice of "auto", "nvenc", "qsv" or "vaapi".
func (d *Detector) Pick(choice, codec string) (Hardware, bool) {
	for _, h := range d.Available() {
		if (choice == "auto" || choice == h.Backend) && slices.Contains(h.Codecs, codec) {
			return h, true
		}
	}
	return Hardware{}, false
}

func detect(ffmpeg string) []Hardware {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	var found []Hardware
	for _, backend := range []struct{ id, name string }{{NVENC, "NVIDIA (NVENC)"}, {QSV, "Intel Quick Sync"}, {VAAPI, "VA-API"}} {
		devices := nodes
		if backend.id == NVENC {
			devices = []string{""}
		}
		for _, device := range devices {
			h := Hardware{Backend: backend.id, Name: backend.name, Device: device}
			for _, codec := range []string{"libx265", "libx264", "libsvtav1"} {
				if works(ffmpeg, backend.id, device, HardwareEncoder(backend.id, codec)) {
					h.Codecs = append(h.Codecs, codec)
				}
			}
			if len(h.Codecs) > 0 {
				found = append(found, h)
				break
			}
		}
	}
	return found
}

// works encodes one generated frame.
func works(ffmpeg, backend, device, encoder string) bool {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	filter := "format=nv12"
	switch backend {
	case VAAPI:
		args = append(args, "-vaapi_device", device)
		filter += ",hwupload"
	case QSV:
		args = append(args, "-init_hw_device", "qsv=hw:hw,child_device="+device)
	}
	args = append(args, "-f", "lavfi", "-i", "color=black:s=640x480:r=25", "-frames:v", "1", "-vf", filter, "-c:v", encoder, "-f", "null", "-")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, ffmpeg, args...).Run() == nil
}
