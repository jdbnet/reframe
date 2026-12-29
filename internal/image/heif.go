package image

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HEIC and AVIF are handled by the libheif command line tools, by way of a PNG, which keeps
// the pixels, the photo details and the colour profile.

// Tool runs one of those programs. The caller can use it to apply limits and cancellation.
type Tool func(name string, args []string) error

func runTool(name string, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

var errNoHeif = errors.New("HEIC and AVIF need the libheif tools (heif-dec and heif-enc), which were not found")

func isHeif(f Format) bool { return f == FormatHEIC || f == FormatAVIF }

// toPNG unpacks a HEIC or AVIF picture, turned the right way up.
func toPNG(run Tool, src, dst string) error {
	for _, name := range []string{"heif-dec", "heif-convert"} {
		if _, err := exec.LookPath(name); err == nil {
			return run(name, []string{src, dst})
		}
	}
	return errNoHeif
}

func fromPNG(run Tool, src, dst string, format Format, quality int) error {
	if _, err := exec.LookPath("heif-enc"); err != nil {
		return errNoHeif
	}
	args := []string{"-q", strconv.Itoa(quality)}
	if format == FormatAVIF {
		args = append(args, "-A")
	}
	return run("heif-enc", append(args, src, "-o", dst))
}

// unpack converts a HEIC or AVIF file into a temporary PNG. Call done when finished with it.
func unpack(run Tool, src string) (png string, done func(), err error) {
	dir, err := os.MkdirTemp("", "reframe-heif-*")
	if err != nil {
		return "", nil, err
	}
	done = func() { _ = os.RemoveAll(dir) }
	png = filepath.Join(dir, "picture.png")
	if err := toPNG(run, src, png); err != nil {
		done()
		return "", nil, err
	}
	return png, done, nil
}

// SniffHeif reads the brands at the start of an ISO media file. Videos use the same container,
// so only picture brands count.
func sniffHeif(head []byte) (Format, bool) {
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return "", false
	}
	size := int(head[0])<<24 | int(head[1])<<16 | int(head[2])<<8 | int(head[3])
	brands := []string{string(head[8:12])}
	for i := 16; i+4 <= min(size, len(head)); i += 4 {
		brands = append(brands, string(head[i:i+4]))
	}
	if !slices.Contains([]string{"heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1", "avif", "avis"}, brands[0]) {
		return "", false
	}
	if slices.Contains(brands, "avif") || slices.Contains(brands, "avis") {
		return FormatAVIF, true
	}
	return FormatHEIC, true
}

// Viewable returns a picture a web browser can show, making a PNG in dir when src is one it
// cannot.
func Viewable(src, dir, name string) (string, error) {
	if format, err := SniffFormat(src); err != nil || format != FormatHEIC {
		return src, err
	}
	dst := filepath.Join(dir, name+".png")
	return dst, toPNG(runTool, src, dst)
}
