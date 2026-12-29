package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jdbnet/reframe/internal/cli"
	"github.com/jdbnet/reframe/internal/remote"
	"github.com/jdbnet/reframe/internal/worker"
)

// remoteOnly serves the app over the network with nothing converting on the server itself.
func remoteOnly(t *testing.T) (client, *httptest.Server, string, string) {
	t.Helper()
	c := start(t)
	c.must("PUT", "/settings/engine", map[string]any{"workers": 0, "audioWorkers": 0, "imageWorkers": 0}, nil)
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	key := func(role string) string {
		var made struct{ Key string }
		c.must("POST", "/api-keys", map[string]any{"name": "test " + role, "role": role}, &made)
		return made.Key
	}
	return c, srv, key("worker"), key("client")
}

// work runs a worker until the test ends.
func work(t *testing.T, o worker.Options) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	o.Poll, o.Beat, o.TempDir = 50*time.Millisecond, 50*time.Millisecond, t.TempDir()
	go func() { done <- worker.Run(ctx, o) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("worker: %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("the worker did not stop")
		}
	})
}

func clip(t *testing.T, path string) {
	t.Helper()
	args := []string{"-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=160x120:d=1", "-c:v", "libx264", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func enqueueVideo(source, out string) map[string]any {
	return map[string]any{
		"paths": []string{source}, "outputMode": "directory", "outputDir": out,
		"profile": map[string]any{"video": map[string]any{"enabled": true, "videoCodec": "libx264", "audioCodec": "copy", "container": "mkv", "crf": "30", "preset": "ultrafast"}},
	}
}

func TestRemoteWorker(t *testing.T) {
	c, srv, workerKey, _ := remoteOnly(t)
	video := filepath.Join(c.media, "clip.mp4")
	clip(t, video)
	picture := c.picture("a.png", 40, 20, color.White)
	out := filepath.Join(c.media, "out")
	c.must("POST", "/jobs", enqueueVideo(video, out), nil)
	c.must("POST", "/jobs", map[string]any{"paths": []string{picture}, "outputMode": "directory", "outputDir": out, "profile": imageProfile("jpeg", 20)}, nil)
	time.Sleep(300 * time.Millisecond)
	var q struct{ Pending int }
	c.must("GET", "/jobs", nil, &q)
	if q.Pending != 2 {
		t.Fatalf("with no local workers %d jobs are waiting, not 2", q.Pending)
	}

	work(t, worker.Options{Server: srv.URL, Key: workerKey})
	for _, done := range c.finished(2) {
		if done.Status != "success" {
			t.Fatalf("%+v", done)
		}
		if info, err := os.Stat(done.ResultPath); err != nil || info.Size() == 0 {
			t.Fatalf("no output: %+v %v", done, err)
		}
	}
	for _, name := range []string{"clip.mkv", "a.jpg"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Error(err)
		}
	}
}

// claim takes a job by hand.
func claim(t *testing.T, srv *httptest.Server, key string) (*remote.Client, remote.Job) {
	t.Helper()
	api, err := remote.NewClient(srv.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	var job remote.Job
	code, err := api.JSON(context.Background(), "POST", "worker/claim", nil, remote.ClaimRequest{Kinds: []string{"image"}}, &job)
	if err != nil || code != http.StatusOK {
		t.Fatalf("claim: %d %v", code, err)
	}
	return api, job
}

func TestRemoteKeysAndLeases(t *testing.T) {
	c, srv, workerKey, clientKey := remoteOnly(t)
	picture := c.picture("a.png", 40, 20, color.White)
	out := filepath.Join(c.media, "out")
	enqueue := map[string]any{"paths": []string{picture}, "outputMode": "directory", "outputDir": out, "profile": imageProfile("jpeg", 0)}

	call := func(key, method, path string, body any) int {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://localhost/api/v1"+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, r)
		return w.Code
	}
	for _, route := range [][2]string{
		{"GET", "/settings"}, {"PUT", "/settings/engine"}, {"GET", "/api-keys"}, {"POST", "/worker/claim"},
		{"GET", "/worker/jobs/1/source"}, {"POST", "/worker/jobs/1/progress"}, {"PUT", "/worker/jobs/1/result"},
	} {
		if code := call(clientKey, route[0], route[1], map[string]any{}); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("client key on %v: %d", route, code)
		}
	}
	if code := call(workerKey, "GET", "/jobs", nil); code != http.StatusForbidden {
		t.Errorf("worker key on the job list: %d", code)
	}
	overwrite := map[string]any{"paths": []string{picture}, "outputMode": "overwrite", "confirmOverwrite": true, "profile": imageProfile("", 0)}
	if code := call(clientKey, "POST", "/jobs", overwrite); code != http.StatusForbidden {
		t.Errorf("client key overwriting: %d", code)
	}

	c.must("POST", "/jobs", enqueue, nil)
	_, job := claim(t, srv, workerKey)
	path := fmt.Sprintf("/worker/jobs/%d/", job.ID)
	for _, lease := range []string{"", "stale"} {
		for _, route := range [][2]string{{"GET", "source"}, {"POST", "progress"}, {"POST", "fail"}, {"PUT", "result"}} {
			if code := call(workerKey, route[0], path+route[1]+"?lease="+lease, map[string]any{}); code != http.StatusNotFound {
				t.Errorf("lease %q on %v: %d", lease, route, code)
			}
		}
	}
	if code := call(workerKey, "POST", path+"progress?lease="+job.Lease, map[string]any{"progress": 5}); code != http.StatusOK {
		t.Errorf("real lease: %d", code)
	}
}

// Cancelling while the result is on its way must not queue the job again.
func TestRemoteCancelDuringUpload(t *testing.T) {
	c, srv, workerKey, _ := remoteOnly(t)
	picture := c.picture("a.png", 40, 20, color.White)
	c.must("POST", "/jobs", map[string]any{"paths": []string{picture}, "outputMode": "directory", "outputDir": filepath.Join(c.media, "out"), "profile": imageProfile("jpeg", 0)}, nil)
	api, job := claim(t, srv, workerKey)

	body, send := io.Pipe()
	req, err := api.Request(context.Background(), "PUT", fmt.Sprintf("worker/jobs/%d/result", job.ID), map[string][]string{"lease": {job.Lease}}, body)
	if err != nil {
		t.Fatal(err)
	}
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		if res, err := api.Send(req); err == nil {
			res.Body.Close()
		}
	}()
	if _, err := send.Write(bytes.Repeat([]byte("x"), 1<<16)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	c.must("POST", fmt.Sprintf("/jobs/%d/cancel", job.ID), nil, nil)
	send.CloseWithError(io.ErrUnexpectedEOF)
	<-answered
	if done := c.finished(1)[0]; done.Status != "cancelled" {
		t.Fatalf("%+v", done)
	}
}

func TestRemoteCancelStopsTheWorker(t *testing.T) {
	c, srv, workerKey, _ := remoteOnly(t)
	video := filepath.Join(c.media, "clip.mp4")
	clip(t, video)
	// An ffmpeg that never finishes, and says which process it is.
	dir := t.TempDir()
	marker, fake := filepath.Join(dir, "pid"), filepath.Join(dir, "ffmpeg")
	script := "#!/bin/sh\necho $$ > '" + marker + ".new'\nmv '" + marker + ".new' '" + marker + "'\nexec sleep 120\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	c.must("POST", "/jobs", enqueueVideo(video, filepath.Join(c.media, "out")), nil)
	work(t, worker.Options{Server: srv.URL, Key: workerKey, FFmpeg: fake, Kinds: []string{"video"}})

	wait := func(what string, ready func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !ready(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal(what)
			}
		}
	}
	var pid int
	wait("ffmpeg did not start", func() bool {
		b, err := os.ReadFile(marker)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil && pid > 0
	})
	var q struct{ Jobs []job }
	c.must("GET", "/jobs", nil, &q)
	c.must("POST", fmt.Sprintf("/jobs/%d/cancel", q.Jobs[0].ID), nil, nil)
	wait("the worker did not stop ffmpeg", func() bool { return syscall.Kill(pid, 0) != nil })
	if done := c.finished(1)[0]; done.Status != "cancelled" {
		t.Fatalf("%+v", done)
	}
}

func TestCommandLineClient(t *testing.T) {
	c, srv, workerKey, clientKey := remoteOnly(t)
	t.Setenv("REFRAME_API_KEY", clientKey)
	local := filepath.Join(t.TempDir(), "holiday.png")
	data, err := os.ReadFile(c.picture("source.png", 40, 20, color.Black))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, data, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(command string, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := cli.Run(context.Background(), command, append([]string{"--server", srv.URL}, args...), &out); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		return out.String()
	}
	if got := run("presets"); !strings.Contains(got, "web-images") {
		t.Fatal(got)
	}
	out := filepath.Join(c.media, "out")
	run("queue", "--output", out, "--upload", "--preset", "Images: web (WebP, up to 1920px)", local)
	if got := run("status"); !strings.Contains(got, "1 waiting") || !strings.Contains(got, "holiday.png") {
		t.Fatal(got)
	}
	work(t, worker.Options{Server: srv.URL, Key: workerKey, Kinds: []string{"image"}})
	if done := c.finished(1)[0]; done.Status != "success" || filepath.Base(done.ResultPath) != "holiday.webp" {
		t.Fatalf("%+v", done)
	}
	if got := run("status"); !strings.Contains(got, "Recently finished") {
		t.Fatal(got)
	}
}
