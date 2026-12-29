package image

import (
	"bytes"
	"image/color"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"

	"github.com/jdbnet/reframe/internal/model"
)

func TestSniffHeifIgnoresVideo(t *testing.T) {
	if _, ok := sniffHeif([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2")); ok {
		t.Error("an MP4 was taken for a picture")
	}
	if f, _ := sniffHeif([]byte("\x00\x00\x00\x1cftypmif1\x00\x00\x00\x00mif1avifmiaf")); f != FormatAVIF {
		t.Errorf("format = %q", f)
	}
}

func TestHeifKeepsPhotoDetails(t *testing.T) {
	for _, tool := range []string{"heif-enc", "heif-dec"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "in.jpg")
	if err := EncodeFile(src, imaging.New(64, 48, color.White), FormatJPEG, DefaultEncodeOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteMetadata(src, FormatJPEG, Metadata{Exif: exif()}); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"avif", "jpeg"} {
		out := filepath.Join(dir, "out."+format)
		if _, err := Apply(src, out, model.ImageSection{Format: format, Quality: 80}); err != nil {
			t.Fatal(err)
		}
		src = out // the second pass reads the AVIF back
		if m := ReadMetadata(out); format == "jpeg" && !bytes.Contains(m.Exif, []byte("Camera")) {
			t.Errorf("%s lost the photo details", format)
		}
		img, got, err := DecodeFile(out)
		// The details say the camera was on its side, so it is turned once and only once.
		if err != nil || string(got) != format || img.Bounds().Dx() != 48 {
			t.Errorf("%s: %q %v %v", format, got, img.Bounds(), err)
		}
	}
}
