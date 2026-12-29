package image

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/model"
)

// exif builds a TIFF block with a camera make, a sideways orientation and a GPS directory.
func exif() []byte {
	le := binary.LittleEndian
	b := []byte("II*\x00")
	b = le.AppendUint32(b, 8)
	entry := func(tag, kind uint16, count, value uint32) {
		b = le.AppendUint16(b, tag)
		b = le.AppendUint16(b, kind)
		b = le.AppendUint32(b, count)
		b = le.AppendUint32(b, value)
	}
	b = le.AppendUint16(b, 3)
	entry(0x010f, 2, 7, 50)   // make
	entry(0x0112, 3, 1, 6)    // orientation
	entry(0x8825, 4, 1, 57)   // GPS
	b = le.AppendUint32(b, 0) // no next directory
	b = append(b, "Camera\x00"...)
	b = le.AppendUint16(b, 1)
	entry(0x0001, 2, 8, 71)
	return append(b, "SECRETN\x00"...)
}

func TestEditExif(t *testing.T) {
	kept := EditExif(exif(), false)
	if !bytes.Contains(kept, []byte("SECRETN")) || binary.LittleEndian.Uint16(kept[30:]) != 1 {
		t.Fatal("location should be kept and orientation reset")
	}
	stripped := EditExif(exif(), true)
	if bytes.Contains(stripped, []byte("SECRETN")) || !bytes.Contains(stripped, []byte("Camera")) {
		t.Fatal("only the location should go")
	}
	if binary.LittleEndian.Uint16(stripped[8:]) != 2 {
		t.Fatal("the GPS pointer should be gone")
	}
	if EditExif([]byte("II*\x00\xff\xff\xff\xff"), true) != nil {
		t.Fatal("a broken block should be dropped")
	}
}

func TestMetadataSurvivesConversion(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.jpg")
	if err := EncodeFile(src, image.NewNRGBA(image.Rect(0, 0, 40, 30)), FormatJPEG, DefaultEncodeOptions()); err != nil {
		t.Fatal(err)
	}
	profile := bytes.Repeat([]byte("icc"), 40000) // spans two JPEG segments
	if _, err := WriteMetadata(src, FormatJPEG, Metadata{Exif: exif(), ICC: profile}); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"jpeg", "png", "webp"} {
		parsed, _ := ParseFormat(format)
		dst := filepath.Join(dir, "out"+parsed.Extension())
		note, err := Apply(src, dst, model.ImageSection{Format: format, Quality: 80})
		if err != nil {
			t.Fatal(format, err)
		}
		got := ReadMetadata(dst)
		if !bytes.Contains(got.Exif, []byte("Camera")) || !bytes.Equal(got.ICC, profile) {
			t.Errorf("%s lost metadata (%s)", format, note)
		}
		// The result must still open, turned the right way up.
		img, _, err := DecodeFile(dst)
		if err != nil {
			t.Fatal(format, err)
		}
		if img.Bounds().Dx() != 30 {
			t.Errorf("%s is %v", format, img.Bounds())
		}
		_ = os.Remove(dst)
	}
}
