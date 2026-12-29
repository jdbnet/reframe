package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jdbnet/reframe/internal/model"
)

func write(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDirectoryModeNeedsAFolder(t *testing.T) {
	if _, err := Destination("/m/a.jpg", "/m", "", model.ModeDirectory, ""); err == nil {
		t.Fatal("expected an error")
	}
	got, err := Destination("/m/x/a.png", "/m", "/out", model.ModeDirectory, ".webp")
	if err != nil || got != "/out/x/a.webp" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestPublishNeverReplacesAnotherFile(t *testing.T) {
	for _, mode := range []string{model.ModeDirectory, model.ModeOverwrite} {
		dir := t.TempDir()
		source := write(t, filepath.Join(dir, "a.png"), "source")
		other := write(t, filepath.Join(dir, "a.webp"), "other")
		final, err := Publish(write(t, filepath.Join(t.TempDir(), "t"), "new"), other, source, mode)
		if err != nil {
			t.Fatal(err)
		}
		if final != filepath.Join(dir, "a (2).webp") || read(t, other) != "other" || read(t, final) != "new" {
			t.Fatalf("%s: %s", mode, final)
		}
		if _, err := os.Stat(source); (err == nil) != (mode == model.ModeDirectory) {
			t.Fatalf("%s: source %v", mode, err)
		}
	}
}

func TestDirectoryModeKeepsSourceWhenDestinationIsSource(t *testing.T) {
	dir := t.TempDir()
	source := write(t, filepath.Join(dir, "a.jpg"), "source")
	final, err := Publish(write(t, filepath.Join(t.TempDir(), "t"), "new"), source, source, model.ModeDirectory)
	if err != nil || final == source || read(t, source) != "source" {
		t.Fatalf("%q %v", final, err)
	}
}

func TestOverwriteReplacesSource(t *testing.T) {
	dir := t.TempDir()
	source := write(t, filepath.Join(dir, "a.jpg"), "source")
	final, err := Publish(write(t, filepath.Join(t.TempDir(), "t"), "new"), source, source, model.ModeOverwrite)
	if err != nil || final != source || read(t, source) != "new" {
		t.Fatalf("%q %v", final, err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 {
		t.Fatalf("staging left behind: %v", left)
	}
}
