// Package worker converts files for a Reframe server on another machine. It needs neither that
// server's configuration nor its database, and trusts nothing it is sent.
package worker

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jdbnet/reframe/internal/classify"
	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/image"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/remote"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/store"
)

type Options struct {
	Server, Key string
	Kinds       []string // of "video", "audio" and "image"; empty takes all
	Cores       int      // 0 uses them all
	FFmpeg      string
	TempDir     string
	// Poll and Beat are how often to ask for work and to report on it.
	Poll, Beat time.Duration
}

const (
	// stalled is how long a transfer may make no progress.
	stalled     = 2 * time.Minute
	uploadTries = 3
)

// errGone means the server no longer wants the job: cancelled, timed out or the key removed.
var errGone = errors.New("the server no longer wants this job")

type worker struct {
	Options
	api    *remote.Client
	runner runner.Runner
}

// Run takes jobs one at a time until the context ends.
func Run(ctx context.Context, o Options) error {
	api, err := remote.NewClient(o.Server, o.Key)
	if err != nil {
		return err
	}
	if len(o.Kinds) == 0 {
		o.Kinds = []string{model.KindVideo, model.KindAudio, model.KindImage}
	}
	for _, k := range o.Kinds {
		if k != model.KindVideo && k != model.KindAudio && k != model.KindImage {
			return fmt.Errorf("unknown kind %q: use video, audio or image", k)
		}
	}
	if o.Cores < 0 {
		return errors.New("cores must be 0 (all) or more")
	}
	if o.Cores > 0 {
		runtime.GOMAXPROCS(min(o.Cores, runtime.NumCPU()))
	}
	if o.FFmpeg == "" {
		o.FFmpeg = "ffmpeg"
	}
	for _, bin := range []string{o.FFmpeg, encoder.ProbeBin(o.FFmpeg)} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s was not found: %w", bin, err)
		}
	}
	switch {
	case o.TempDir != "":
		if err := os.MkdirAll(o.TempDir, 0o700); err != nil {
			return err
		}
	default:
		var scratch bool
		if o.TempDir, scratch, err = workDir(); err != nil {
			return fmt.Errorf("set TEMP_DIR: %w", err)
		}
		if scratch {
			defer os.RemoveAll(o.TempDir)
		}
	}
	if o.Poll <= 0 {
		o.Poll = 5 * time.Second
	}
	if o.Beat <= 0 {
		o.Beat = 5 * time.Second
	}
	if api.Insecure() {
		slog.Warn("the server address is plain http, so the key and your files can be read on the way; use https")
	}
	w := worker{Options: o, api: api, runner: runner.Runner{
		FFmpegPath: o.FFmpeg, TempDir: o.TempDir, Hardware: &encoder.Detector{FFmpeg: o.FFmpeg},
	}}
	slog.Info("waiting for work", "kinds", strings.Join(o.Kinds, ","))

	wait := o.Poll
	for ctx.Err() == nil {
		var job remote.Job
		code, err := api.JSON(ctx, "POST", "worker/claim", nil, remote.ClaimRequest{Kinds: o.Kinds}, &job)
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden || (code >= 300 && code < 400):
			return err
		case err != nil:
			if ctx.Err() != nil {
				return nil
			}
			wait = min(wait*2, max(time.Minute, o.Poll))
			slog.Warn("could not ask for work", "err", err, "again in", wait)
		case code == http.StatusNoContent:
			wait = o.Poll
		default:
			// A job that went wrong waits a little before the next, so faults do not spin.
			if w.handle(ctx, job) {
				wait = 0
			} else {
				wait = o.Poll
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		if wait == 0 {
			wait = o.Poll
		}
	}
	return nil
}

// workDir is a folder in the user's cache or, for an account with none, such as a container's,
// a private one in the system's temporary folder, which is removed on the way out.
func workDir() (dir string, scratch bool, err error) {
	if cache, err := os.UserCacheDir(); err == nil {
		dir = filepath.Join(cache, "reframe-worker")
		if err := os.MkdirAll(dir, 0o700); err == nil {
			return dir, false, nil
		}
	}
	dir, err = os.MkdirTemp("", "reframe-worker-*")
	return dir, true, err
}

// plan is a job after everything in it has been checked.
type plan struct {
	sections             model.Sections
	sourceExt, outputExt string
}

func check(job remote.Job, kinds []string) (plan, error) {
	var p plan
	if !slices.Contains(kinds, job.Kind) {
		return p, errors.New("the job is of a kind this worker did not ask for")
	}
	if job.Size < 0 || job.Size > math.MaxInt64/4 {
		return p, errors.New("the job has an impossible size")
	}
	p.sourceExt, p.outputExt = strings.ToLower(job.SourceExt), strings.ToLower(job.OutputExt)
	switch job.Kind {
	case model.KindImage:
		p.sections.Image = job.Sections.Image
		// Pictures are recognised by their contents, so an odd extension is just dropped.
		for _, ext := range []*string{&p.sourceExt, &p.outputExt} {
			if _, ok := image.ParseFormat(*ext); !ok || !strings.HasPrefix(*ext, ".") {
				*ext = ""
			}
		}
	case model.KindAudio, model.KindVideo:
		p.sections.Audio, p.sections.Video = job.Sections.Audio, job.Sections.Video
		known := []string{".mkv", ".mp4"}
		if job.Kind == model.KindAudio {
			p.sections.Video = model.VideoSection{}
			known = []string{".mp3", ".m4a", ".opus", ".ogg", ".flac", ".wav"}
		} else {
			p.sections.Audio = model.AudioSection{}
		}
		// The name is made up here, so only the extension has to be one that is recognised.
		if !strings.HasPrefix(p.sourceExt, ".") || !classify.MediaName("in"+p.sourceExt) {
			return p, fmt.Errorf("unsupported source type %q", job.SourceExt)
		}
		if !slices.Contains(known, p.outputExt) {
			return p, fmt.Errorf("unsupported output type %q", job.OutputExt)
		}
	default:
		return p, errors.New("unknown kind of job")
	}
	if !p.sections.SectionEnabled(job.Kind) {
		return p, errors.New("the job's settings are switched off")
	}
	return p, p.sections.Validate()
}

// handle converts one job and reports how it went. It is true when the result was accepted.
func (w worker) handle(ctx context.Context, job remote.Job) bool {
	if job.ID <= 0 || job.Lease == "" || len(job.Lease) > 128 {
		slog.Error("the server sent a job that cannot be answered")
		return false
	}
	log := slog.With("job", job.ID, "file", remote.Printable(job.Name))
	p, err := check(job, w.Kinds)
	if err != nil {
		log.Error("job refused", "err", err)
		w.fail(ctx, job, "", err)
		return false
	}
	log.Info("job started")

	jobCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var progress atomic.Uint64
	beating := make(chan struct{})
	go func() {
		defer close(beating)
		w.heartbeat(jobCtx, cancel, job, &progress)
	}()

	command, err := w.convert(jobCtx, job, p, &progress)
	gone := errors.Is(context.Cause(jobCtx), errGone)
	cancel(nil)
	<-beating
	switch {
	case err == nil:
		log.Info("job done")
		return true
	case ctx.Err() != nil:
		log.Info("stopping; the server will queue the job again")
	case gone || remote.Status(err) == http.StatusNotFound:
		log.Info("job given up: " + errGone.Error())
	default:
		log.Error("job failed", "err", err)
		w.fail(ctx, job, command, err)
	}
	return false
}

func (w worker) path(job remote.Job, what string) (string, url.Values) {
	return "worker/jobs/" + strconv.FormatInt(job.ID, 10) + "/" + what, url.Values{"lease": {job.Lease}}
}

// heartbeat reports progress, changed or not, which is how the server knows the job is alive.
func (w worker) heartbeat(ctx context.Context, cancel context.CancelCauseFunc, job remote.Job, progress *atomic.Uint64) {
	tick := time.NewTicker(w.Beat)
	defer tick.Stop()
	path, query := w.path(job, "progress")
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		body := remote.Progress{Progress: math.Float64frombits(progress.Load())}
		switch code, err := w.api.JSON(ctx, "POST", path, query, body, nil); {
		case code == http.StatusNotFound || code == http.StatusUnauthorized:
			cancel(errGone)
			return
		case err != nil && ctx.Err() == nil:
			slog.Warn("could not report progress", "job", job.ID, "err", err)
		}
	}
}

func (w worker) fail(ctx context.Context, job remote.Job, command string, reason error) {
	path, query := w.path(job, "fail")
	body := remote.Failure{Error: clip(reason.Error(), 2000), Command: clip(command, 16000)}
	if _, err := w.api.JSON(ctx, "POST", path, query, body, nil); err != nil {
		slog.Warn("could not report the failure", "job", job.ID, "err", err)
	}
}

func clip(s string, n int) string { return strings.ToValidUTF8(s[:min(len(s), n)], "") }

// convert fetches, converts and sends back one file. It returns the ffmpeg command, if any.
func (w worker) convert(ctx context.Context, job remote.Job, p plan, progress *atomic.Uint64) (string, error) {
	work, err := os.MkdirTemp(w.TempDir, "worker-job-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	var disk syscall.Statfs_t
	if err := syscall.Statfs(work, &disk); err == nil && uint64(disk.Bavail)*uint64(disk.Bsize) < uint64(job.Size)*2 {
		return "", errors.New("not enough disk space on the worker")
	}
	in, out := filepath.Join(work, "in"+p.sourceExt), filepath.Join(work, "out"+p.outputExt)
	if err := w.download(ctx, job, in); err != nil {
		return "", fmt.Errorf("fetching the file: %w", err)
	}
	local := store.Job{ID: job.ID, Kind: job.Kind}
	note, err := w.runner.Transcode(ctx, &local, p.sections, in, out, runner.Limits{Cores: w.Cores},
		func(v float64) { progress.Store(math.Float64bits(v)) })
	if err != nil {
		return local.Command, err
	}
	progress.Store(math.Float64bits(100))
	for try := 1; ; try++ {
		err = w.upload(ctx, job, out, note, local.Command)
		code := remote.Status(err)
		// Only a broken connection or a fault on the server is worth another try.
		if err == nil || ctx.Err() != nil || (code != 0 && code < 500) || try == uploadTries {
			break
		}
		slog.Warn("could not send the result, trying again", "job", job.ID, "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(w.Poll):
		}
	}
	if err != nil {
		return local.Command, fmt.Errorf("sending the result: %w", err)
	}
	return local.Command, nil
}

// watched gives up on a transfer that stops moving. It stops watching at the end of the data,
// since the server may then take a while to answer.
type watched struct {
	r     io.Reader
	timer *time.Timer
}

func (w watched) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if err != nil {
		w.timer.Stop()
	} else {
		w.timer.Reset(stalled)
	}
	return n, err
}

func (w worker) download(ctx context.Context, job remote.Job, to string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(stalled, cancel)
	defer timer.Stop()
	path, query := w.path(job, "source")
	req, err := w.api.Request(ctx, "GET", path, query, nil)
	if err != nil {
		return err
	}
	res, err := w.api.Send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	f, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	// Never more than the size that was promised.
	n, err := io.Copy(f, io.LimitReader(watched{res.Body, timer}, job.Size+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n != job.Size {
		return errors.New("the file is not the size the server said it was")
	}
	return nil
}

func (w worker) upload(ctx context.Context, job remote.Job, from, note, command string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(stalled, cancel)
	defer timer.Stop()
	path, query := w.path(job, "result")
	req, err := w.api.Request(ctx, "PUT", path, query, watched{f, timer})
	if err != nil {
		return err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(remote.NoteHeader, base64.StdEncoding.EncodeToString([]byte(clip(note, 2000))))
	req.Header.Set(remote.CommandHeader, base64.StdEncoding.EncodeToString([]byte(clip(command, 16000))))
	res, err := w.api.Send(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}
