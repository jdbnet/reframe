package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	stdimage "image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/testdb"
)

type client struct {
	t     *testing.T
	h     http.Handler
	media string
}

func start(t *testing.T) client {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	media := filepath.Join(base, "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		DBDriver: config.SQLite, DataDir: filepath.Join(base, "data"), TempDir: filepath.Join(base, "tmp"),
		FFmpegPath: "ffmpeg", AuthDisabled: true, AdminUsername: "admin", MediaRoots: []string{media}, MaxUploadMB: 1,
	}
	// TEST_DB_HOST runs the same tests against MariaDB.
	if driver := testdb.Drivers(); len(driver) > 1 {
		testdb.MariaDB(t, &cfg)
	}
	a, err := Start(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	c := client{t, a.Handler, media}
	c.must("PUT", "/settings/engine", map[string]any{"workers": 2, "threads": 0, "minFreeGb": 0}, nil)
	return c
}

func (c client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var b bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, "http://localhost/api/v1"+path, &b)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func (c client) must(method, path string, body, into any) {
	c.t.Helper()
	w := c.do(method, path, body)
	if w.Code != http.StatusOK {
		c.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			c.t.Fatal(err)
		}
	}
}

type job struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	SourcePath string `json:"sourcePath"`
	ResultPath string `json:"resultPath"`
	Error      string `json:"error"`
	Detail     string `json:"detail"`
}

// finished waits for n jobs to reach history.
func (c client) finished(n int) []job {
	c.t.Helper()
	var h struct {
		Jobs []job `json:"jobs"`
	}
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		c.must("GET", "/history", nil, &h)
		if len(h.Jobs) >= n {
			return h.Jobs
		}
	}
	c.t.Fatalf("only %d of %d jobs finished", len(h.Jobs), n)
	return nil
}

func (c client) picture(name string, w, h int, fill color.Color) string {
	c.t.Helper()
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, fill)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		c.t.Fatal(err)
	}
	path := filepath.Join(c.media, name)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		c.t.Fatal(err)
	}
	return path
}

func imageProfile(format string, width int) map[string]any {
	return map[string]any{"image": map[string]any{
		"enabled": true, "format": format, "width": width, "height": 0, "fitMode": "fit", "preserveAspect": true, "quality": 80,
	}}
}

func TestOneOffNeedsAnOutputFolder(t *testing.T) {
	c := start(t)
	source := c.picture("a.png", 40, 20, color.White)
	before, _ := os.ReadFile(source)
	w := c.do("POST", "/jobs", map[string]any{"paths": []string{source}, "outputMode": "directory", "outputDir": "", "profile": imageProfile("", 10)})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if after, _ := os.ReadFile(source); !bytes.Equal(before, after) {
		t.Fatal("source changed")
	}
	// Saving back into the source folder must not replace the source either.
	c.must("POST", "/jobs", map[string]any{"paths": []string{source}, "outputMode": "directory", "outputDir": c.media, "profile": imageProfile("", 10)}, nil)
	done := c.finished(1)[0]
	if done.Status != "success" || done.ResultPath == source {
		t.Fatalf("%+v", done)
	}
	if after, _ := os.ReadFile(source); !bytes.Equal(before, after) {
		t.Fatal("source changed")
	}
}

func TestPausedJobsRunAfterResume(t *testing.T) {
	c := start(t)
	source := c.picture("a.png", 40, 20, color.Transparent)
	c.must("PUT", "/queue", map[string]any{"paused": true}, nil)
	c.must("POST", "/jobs", map[string]any{"paths": []string{source}, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"), "profile": imageProfile("jpeg", 0)}, nil)
	time.Sleep(300 * time.Millisecond)
	var q struct {
		Pending int `json:"pending"`
	}
	c.must("GET", "/jobs", nil, &q)
	if q.Pending != 1 {
		t.Fatalf("pending %d", q.Pending)
	}
	c.must("PUT", "/queue", map[string]any{"paused": false}, nil)
	done := c.finished(1)[0]
	if done.Status != "success" {
		t.Fatalf("%+v", done)
	}
}

func TestVideoAndAudio(t *testing.T) {
	c := start(t)
	video, audio := filepath.Join(c.media, "clip.mp4"), filepath.Join(c.media, "tone.wav")
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "testsrc=s=320x240:d=1", "-f", "lavfi", "-i", "sine=d=1", "-c:v", "libx264", "-shortest", video},
		{"-f", "lavfi", "-i", "sine=d=1", audio},
	} {
		if out, err := exec.Command("ffmpeg", append([]string{"-loglevel", "error"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	out := filepath.Join(c.media, "out")
	c.must("POST", "/jobs", map[string]any{
		"paths": []string{c.media}, "outputMode": "directory", "outputDir": out,
		"profile": map[string]any{
			"video": map[string]any{"enabled": true, "videoCodec": "libx264", "audioCodec": "aac", "container": "mkv", "crf": "30", "preset": "ultrafast", "resolution": "120p", "keepExtraStreams": true},
			"audio": map[string]any{"enabled": true, "codec": "libmp3lame", "bitrate": "128k", "container": "mp3"},
		},
	}, nil)
	for _, done := range c.finished(2) {
		if done.Status != "success" {
			t.Fatalf("%+v", done)
		}
	}
	for _, name := range []string{"clip.mkv", "tone.mp3"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Error(err)
		}
	}
	if w := c.do("GET", "/files/thumbnail?path="+video, nil); w.Code != http.StatusOK {
		t.Errorf("video thumbnail: %d", w.Code)
	}
}

func TestWatchFolderUpdates(t *testing.T) {
	c := start(t)
	first, second := filepath.Join(c.media, "a"), filepath.Join(c.media, "b")
	outside := t.TempDir()
	for _, d := range []string{first, second} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	body := func(path string) map[string]any {
		return map[string]any{"path": path, "enabled": true, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"), "profile": imageProfile("jpeg", 0)}
	}
	var folder struct {
		ID int64 `json:"id"`
	}
	c.must("POST", "/folders", body(first), &folder)
	url := fmt.Sprintf("/folders/%d", folder.ID)
	c.must("PUT", url, body(second), nil) // moving a folder works
	for _, w := range []*httptest.ResponseRecorder{c.do("PUT", url, body(outside)), c.do("PUT", "/folders/999", body(first))} {
		if w.Code == http.StatusOK {
			t.Fatalf("accepted: %s", w.Body)
		}
	}

	// A settled file is queued by a scan, once, and clearing history does not bring it back.
	source := c.picture("b/x.png", 10, 10, color.Black)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(source, old, old); err != nil {
		t.Fatal(err)
	}
	var scan struct{ Queued, Waiting int }
	c.must("POST", url+"/scan", nil, &scan)
	if scan.Queued != 1 {
		t.Fatalf("%+v", scan)
	}
	if done := c.finished(1)[0]; done.Status != "success" {
		t.Fatalf("%+v", done)
	}
	c.must("DELETE", "/history", nil, nil)
	c.must("POST", url+"/scan", nil, &scan)
	if scan.Queued != 0 {
		t.Fatalf("queued again: %+v", scan)
	}
	// A file still being written waits.
	c.picture("b/y.png", 10, 10, color.Black)
	c.must("POST", url+"/scan", nil, &scan)
	if scan.Queued != 0 || scan.Waiting != 1 {
		t.Fatalf("%+v", scan)
	}
}

func TestWatchFolderNewOnly(t *testing.T) {
	c := start(t)
	dir := filepath.Join(c.media, "library")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	age := func(path string) {
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	age(c.picture("library/already.png", 10, 10, color.Black))
	var folder struct {
		ID int64 `json:"id"`
	}
	c.must("POST", "/folders", map[string]any{
		"path": dir, "enabled": true, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"),
		"profile": imageProfile("jpeg", 0), "newOnly": true,
	}, &folder)
	age(c.picture("library/later.png", 12, 12, color.White))
	var scan struct{ Queued, Waiting int }
	c.must("POST", fmt.Sprintf("/folders/%d/scan", folder.ID), nil, &scan)
	if scan.Queued != 1 {
		t.Fatalf("only the later file should be queued: %+v", scan)
	}
	if done := c.finished(1)[0]; filepath.Base(done.SourcePath) != "later.png" {
		t.Fatalf("%+v", done)
	}
}

func TestWatchFolderStartsOnExisting(t *testing.T) {
	c := start(t)
	dir := filepath.Join(c.media, "library")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(c.picture("library/already.png", 10, 10, color.Black), old, old); err != nil {
		t.Fatal(err)
	}
	c.must("POST", "/folders", map[string]any{
		"path": dir, "enabled": true, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"),
		"profile": imageProfile("jpeg", 0),
	}, nil)
	// No scan was asked for.
	if done := c.finished(1)[0]; done.Status != "success" {
		t.Fatalf("%+v", done)
	}
}

func TestUploadAndDownload(t *testing.T) {
	c := start(t)
	upload := func(name string, size int) *httptest.ResponseRecorder {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		part, err := mw.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(bytes.Repeat([]byte("x"), size))
		_ = mw.Close()
		r := httptest.NewRequest("POST", "http://localhost/api/v1/uploads", &b)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, r)
		return w
	}
	if w := upload("page.html", 10); w.Code != http.StatusBadRequest {
		t.Errorf("html accepted: %d", w.Code)
	}
	if w := upload("big.png", 2<<20); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too big: %d %s", w.Code, w.Body)
	}
	w := upload("../../.evil.png", 10)
	var saved struct{ Paths []string }
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || len(saved.Paths) != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !strings.HasSuffix(saved.Paths[0], "/uploads/evil.png") {
		t.Fatalf("saved as %s", saved.Paths[0])
	}
	if w := c.do("GET", "/files/download?path="+saved.Paths[0], nil); w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("download: %d", w.Code)
	}
	for _, path := range []string{"/etc/passwd", filepath.Join(filepath.Dir(c.media), "data", "secret.key")} {
		if w := c.do("GET", "/files/download?path="+path, nil); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	c.must("DELETE", "/files?path="+saved.Paths[0], nil, nil)
}

func TestSecretsAreNotReturned(t *testing.T) {
	c := start(t)
	c.must("PUT", "/settings/notifications", map[string]any{"events": []string{"failed"}, "webhookUrl": "https://example.com/hook/s3cret", "gotifyUrl": "https://example.com", "gotifyToken": "s3cret"}, nil)
	w := c.do("GET", "/settings", nil)
	if strings.Contains(w.Body.String(), "s3cret") || !strings.Contains(w.Body.String(), `"hasGotifyToken":true`) {
		t.Fatal(w.Body.String())
	}
	// Pointing Gotify somewhere else drops the saved token.
	c.must("PUT", "/settings/notifications", map[string]any{"events": []string{"failed"}, "gotifyUrl": "https://other.example.com"}, nil)
	if w := c.do("GET", "/settings", nil); !strings.Contains(w.Body.String(), `"hasGotifyToken":false`) {
		t.Fatal(w.Body.String())
	}
}

func TestRejectsUnknownHostWithoutLogin(t *testing.T) {
	c := start(t)
	r := httptest.NewRequest("GET", "http://evil.example/api/v1/jobs", nil)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("got %d", w.Code)
	}
}

func TestBulkCancelAndRetryFailed(t *testing.T) {
	c := start(t)
	c.must("PUT", "/queue", map[string]any{"paused": true}, nil)
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(c.media, name), []byte("\x89PNG not really"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	enqueue := map[string]any{
		"paths": []string{c.media}, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"),
		"profile": map[string]any{"image": map[string]any{"enabled": true, "format": "jpeg"}},
	}
	c.must("POST", "/jobs", enqueue, nil)
	type queue struct {
		Jobs []struct {
			ID int64 `json:"id"`
		} `json:"jobs"`
		Pending int `json:"pending"`
	}
	var q queue
	c.must("GET", "/jobs", nil, &q)
	if q.Pending != 2 {
		t.Fatalf("pending = %d", q.Pending)
	}
	c.must("POST", "/jobs/bulk", map[string]any{"ids": []int64{q.Jobs[0].ID}, "action": "cancel"}, nil)

	// The other one fails, because it is not really a picture.
	c.must("PUT", "/queue", map[string]any{"paused": false}, nil)
	failed := func() int {
		var h struct {
			Total int `json:"total"`
		}
		c.must("GET", "/history?status=failed", nil, &h)
		return h.Total
	}
	for deadline := time.Now().Add(10 * time.Second); failed() == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the job did not fail")
		}
	}
	c.must("PUT", "/queue", map[string]any{"paused": true}, nil)
	var retried struct {
		Queued int `json:"queued"`
	}
	c.must("POST", "/history/retry-failed", nil, &retried)
	if retried.Queued != 1 {
		t.Errorf("queued = %d", retried.Queued)
	}
	// Trying again does nothing while the retry is still waiting.
	c.must("POST", "/history/retry-failed", nil, &retried)
	if retried.Queued != 0 {
		t.Errorf("queued the same file twice: %d", retried.Queued)
	}
}

func TestPresets(t *testing.T) {
	c := start(t)
	type preset struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		BuiltIn bool   `json:"builtIn"`
	}
	profile := map[string]any{"image": map[string]any{"enabled": true, "format": "webp"}}
	var saved preset
	c.must("POST", "/presets", map[string]any{"name": " Mine ", "profile": profile}, &saved)
	c.must("POST", "/presets", map[string]any{"name": "mine", "profile": profile}, nil)
	var list []preset
	c.must("GET", "/presets", nil, &list)
	own := 0
	for _, p := range list {
		if !p.BuiltIn {
			own++
		}
	}
	if own != 1 || len(list) < 2 {
		t.Errorf("saved %d of %d presets", own, len(list))
	}
	if w := c.do("POST", "/presets", map[string]any{"name": "", "profile": profile}); w.Code != http.StatusBadRequest {
		t.Errorf("unnamed preset: %d", w.Code)
	}
	c.must("DELETE", "/presets/"+saved.ID, nil, nil)
	c.must("GET", "/presets", nil, &list)
	for _, p := range list {
		if !p.BuiltIn {
			t.Errorf("%s was not deleted", p.Name)
		}
	}
}

func TestSampleConversion(t *testing.T) {
	c := start(t)
	src := filepath.Join(c.media, "long.mkv")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=320x240:d=40:r=5",
		"-c:v", "libx264", "-preset", "ultrafast", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var started struct {
		ID string `json:"id"`
	}
	c.must("POST", "/preview/test", map[string]any{"path": src, "profile": map[string]any{"video": map[string]any{
		"enabled": true, "videoCodec": "libx264", "audioCodec": "copy", "container": "mkv", "preset": "ultrafast", "crf": "30",
	}}}, &started)
	var test struct {
		Status    string  `json:"status"`
		Error     string  `json:"error"`
		Seconds   float64 `json:"seconds"`
		Estimate  int64   `json:"estimate"`
		HasBefore bool    `json:"hasBefore"`
	}
	for deadline := time.Now().Add(30 * time.Second); test.Status != "done"; time.Sleep(100 * time.Millisecond) {
		c.must("GET", "/preview/test/"+started.ID, nil, &test)
		if test.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("test %s: %s", test.Status, test.Error)
		}
	}
	if test.Seconds != 30 || test.Estimate <= 0 || !test.HasBefore {
		t.Errorf("result = %+v", test)
	}
	for _, which := range []string{"before", "after"} {
		if w := c.do("GET", "/preview/test/"+started.ID+"/"+which, nil); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
			t.Errorf("%s: %d %s", which, w.Code, w.Header().Get("Content-Type"))
		}
	}
	c.must("DELETE", "/preview/test/"+started.ID, nil, nil)
	if w := c.do("GET", "/preview/test/"+started.ID+"/after", nil); w.Code != http.StatusNotFound {
		t.Errorf("after deleting: %d", w.Code)
	}
}

func TestLibraryScan(t *testing.T) {
	c := start(t)
	for _, v := range []struct{ name, codec string }{{"old.mkv", "libx264"}, {"new.mkv", "libx265"}} {
		if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=320x240:d=1:r=5",
			"-c:v", v.codec, "-preset", "ultrafast", "-x265-params", "log-level=error", filepath.Join(c.media, v.name)).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var report struct {
		Files       int   `json:"files"`
		Convert     int   `json:"convert"`
		Skip        int   `json:"skip"`
		ConvertSize int64 `json:"convertSize"`
		Estimate    int64 `json:"estimate"`
	}
	c.must("POST", "/scan-library", map[string]any{"path": c.media, "profile": map[string]any{"video": map[string]any{
		"enabled": true, "videoCodec": "libx265", "audioCodec": "copy", "container": "mkv", "skipMatching": true,
	}}}, &report)
	if report.Files != 2 || report.Convert != 1 || report.Skip != 1 || report.Estimate >= report.ConvertSize {
		t.Errorf("report = %+v", report)
	}
}
