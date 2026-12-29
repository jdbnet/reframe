package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSandbox(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	media, outside := filepath.Join(base, "media"), filepath.Join(base, "outside")
	data := filepath.Join(media, "data")
	uploads := filepath.Join(data, "uploads")
	for _, d := range []string{media, outside, uploads} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(media, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(media, "dangling")); err != nil {
		t.Fatal(err)
	}
	s := Sandbox{Roots: []Root{{Path: media}, {Path: uploads}}, Private: data}
	for path, ok := range map[string]bool{
		media:                                   true,
		filepath.Join(media, "new", "file.mkv"): true,
		filepath.Join(uploads, "a.jpg"):         true,
		filepath.Join(data, "reframe.db"):       false,
		outside:                                 false,
		filepath.Join(media, "..", "outside"):   false,
		filepath.Join(media, "link", "x"):       false,
		filepath.Join(media, "dangling"):        false,
		"relative":                              false,
	} {
		if _, err := s.Check(path); (err == nil) != ok {
			t.Errorf("%s: err=%v, want ok=%v", path, err, ok)
		}
	}
}
