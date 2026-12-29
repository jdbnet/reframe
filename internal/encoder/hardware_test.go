package encoder

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// Encodes with whatever graphics hardware the machine running the tests has.
func TestHardwareEncodes(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	found := (&Detector{}).Available()
	if len(found) == 0 {
		t.Skip("no graphics encoder")
	}
	dir := t.TempDir()
	for name, pixels := range map[string]string{"8bit": "yuv420p", "10bit": "yuv420p10le"} {
		src := filepath.Join(dir, name+".mkv")
		if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=640x360:d=1:r=25",
			"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", pixels, "-x265-params", "log-level=error", src).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		m, err := Probe("ffprobe", src)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range found {
			for _, codec := range h.Codecs {
				out := filepath.Join(dir, name+"-"+h.Backend+"-"+codec+".mkv")
				p, err := Video(src, out, m, VideoOptions{Codec: codec, Backend: h.Backend, Device: h.Device, CRF: "28", Preset: "medium", Resolution: "240p"})
				if err != nil {
					t.Fatal(err)
				}
				if msg, err := exec.Command("ffmpeg", p.Args...).CombinedOutput(); err != nil {
					t.Errorf("%s %s %s: %v: %s", h.Backend, codec, name, err, msg)
					continue
				}
				got, err := Probe("ffprobe", out)
				if picture, _ := got.Video(); err != nil || picture.Height != 240 || picture.Codec != ProbeCodecName(codec) {
					t.Errorf("%s %s %s: %+v %v", h.Backend, codec, name, picture, err)
				}
			}
		}
		t.Logf("%s tried on %+v", name, found)
	}
}
