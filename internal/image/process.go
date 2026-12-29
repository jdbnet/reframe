// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package image

import (
	"bytes"
	"fmt"
	stdimage "image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"

	"github.com/disintegration/imaging"

	"github.com/jdbnet/reframe/internal/model"
)

// Skip reports whether the file already is what was asked for.
func Skip(path string, sec model.ImageSection) (bool, string, error) {
	img, format, err := DecodeFile(path)
	if err != nil {
		return false, "", err
	}
	b := img.Bounds()
	skip, detail := ShouldSkip(string(format), b.Dx(), b.Dy(), Target{
		Format: sec.Format, Width: sec.Width, Height: sec.Height,
		FitMode: sec.FitMode, PreserveAspect: sec.PreserveAspect,
	})
	if skip && sec.RemoveLocation && hasLocation(ReadMetadata(path).Exif) {
		return false, "", nil
	}
	return skip, detail, nil
}

// Apply decodes, optionally resizes, and writes the image. The note says what was lost, if anything.
func Apply(srcPath, dstPath string, sec model.ImageSection) (note string, err error) {
	return ApplyWith(runTool, srcPath, dstPath, sec)
}

// ApplyWith is Apply with the caller running any outside programs.
func ApplyWith(run Tool, srcPath, dstPath string, sec model.ImageSection) (note string, err error) {
	format, _, err := Info(srcPath)
	if err != nil {
		return "", err
	}
	if isHeif(format) {
		png, done, err := unpack(run, srcPath)
		if err != nil {
			return "", err
		}
		defer done()
		srcPath = png
	}
	img, decoded, err := DecodeFile(srcPath)
	if err != nil {
		return "", err
	}
	if !isHeif(format) {
		format = decoded
	}
	outFmt := format
	if sec.Format != "" {
		parsed, ok := ParseFormat(sec.Format)
		if !ok {
			return "", fmt.Errorf("unknown image format %s", sec.Format)
		}
		outFmt = parsed
	}
	if format == FormatGIF {
		anim, err := decodeAnimation(srcPath)
		if err != nil {
			return "", err
		}
		if len(anim.Image) > 1 {
			if outFmt == FormatGIF {
				return "", writeAnimation(dstPath, anim, sec)
			}
			note = "Animation dropped, first frame only"
		}
	}
	opts := DefaultEncodeOptions()
	if sec.Quality > 0 {
		opts.JPEGQuality = sec.Quality
	}
	// HEIC and AVIF are written as a PNG first, then packed.
	target, written := dstPath, outFmt
	if isHeif(outFmt) {
		target, written = dstPath+".png", FormatPNG
		defer os.Remove(target)
	}
	if err := EncodeFile(target, resize(img, sec), written, opts); err != nil {
		return "", err
	}
	meta := ReadMetadata(srcPath)
	if len(meta.Exif) > 0 {
		if meta.Exif = EditExif(meta.Exif, sec.RemoveLocation); meta.Exif == nil {
			note = join(note, "Damaged photo details were left out")
		}
	}
	held, err := WriteMetadata(target, written, meta)
	if err != nil {
		return "", err
	}
	if isHeif(outFmt) {
		if err := fromPNG(run, target, dstPath, outFmt, opts.JPEGQuality); err != nil {
			return "", err
		}
	}
	if !held {
		note = join(note, "Photo details and colour profile cannot be kept in "+string(outFmt))
	}
	return note, nil
}

// hasLocation reports whether removing the location would change the photo details.
func hasLocation(exif []byte) bool {
	return len(exif) > 0 && !bytes.Equal(EditExif(exif, false), EditExif(exif, true))
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func decodeAnimation(path string) (*gif.GIF, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := gif.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	g, err := gif.DecodeAll(f)
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height)*int64(len(g.Image)) > 4*MaxPixels {
		return nil, fmt.Errorf("animation is too large (%d frames of %dx%d)", len(g.Image), cfg.Width, cfg.Height)
	}
	return g, nil
}

// writeAnimation composites each frame onto the full canvas before resizing, because GIF frames
// are usually partial.
func writeAnimation(path string, src *gif.GIF, sec model.ImageSection) error {
	canvas := stdimage.NewRGBA(stdimage.Rect(0, 0, src.Config.Width, src.Config.Height))
	out := &gif.GIF{LoopCount: src.LoopCount}
	for i, frame := range src.Image {
		disposal := byte(gif.DisposalNone)
		if i < len(src.Disposal) {
			disposal = src.Disposal[i]
		}
		var previous *stdimage.RGBA
		if disposal == gif.DisposalPrevious {
			previous = stdimage.NewRGBA(canvas.Bounds())
			copy(previous.Pix, canvas.Pix)
		}
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		resized := resize(canvas, sec)
		palette := append(color.Palette{color.Transparent}, frame.Palette...)
		if len(palette) > 256 {
			palette = palette[:256]
		}
		p := stdimage.NewPaletted(stdimage.Rect(0, 0, resized.Bounds().Dx(), resized.Bounds().Dy()), palette)
		draw.Draw(p, p.Bounds(), resized, resized.Bounds().Min, draw.Src)
		out.Image = append(out.Image, p)
		out.Delay = append(out.Delay, src.Delay[i])
		out.Disposal = append(out.Disposal, gif.DisposalBackground)
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), stdimage.Transparent, stdimage.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = previous
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := gif.EncodeAll(f, out); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func resize(img stdimage.Image, sec model.ImageSection) stdimage.Image {
	w, h := sec.Width, sec.Height
	if w <= 0 && h <= 0 {
		return img
	}
	switch {
	case w > 0 && h > 0 && sec.FitMode != "exact" && sec.PreserveAspect:
		return imaging.Fit(img, w, h, imaging.Lanczos)
	default:
		// A zero side is worked out from the other.
		return imaging.Resize(img, max(w, 0), max(h, 0), imaging.Lanczos)
	}
}
