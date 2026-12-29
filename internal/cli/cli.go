// Package cli is the commands that talk to a Reframe server: worker, queue, presets and status.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/remote"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
	"github.com/jdbnet/reframe/internal/worker"
)

// Usage describes every command.
const Usage = `Usage:
  reframe [serve]       run the server
  reframe version       print the version

  reframe worker --server URL [--kinds video,audio,image] [--cores N]
      Convert files for a server. Needs a worker key in REFRAME_WORKER_KEY.
      FFMPEG_PATH and TEMP_DIR are honoured.

  reframe queue --server URL --output DIR [--preset ID-or-name]... [--upload] FILE...
      Queue files to convert into DIR, a folder on the server. FILEs are paths on the
      server, or with --upload, local files to send first.
  reframe presets --server URL
  reframe status --server URL
      These three need an API key in REFRAME_API_KEY.
`

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// Run performs one of the commands.
func Run(ctx context.Context, command string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("reframe "+command, flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() { _, _ = io.WriteString(out, Usage) }
	server := flags.String("server", "", "address of the server")
	var kinds, output *string
	var cores *int
	var upload *bool
	var presets list
	switch command {
	case "worker":
		kinds = flags.String("kinds", "video,audio,image", "what to convert")
		cores = flags.Int("cores", 0, "CPU cores to use; 0 means all")
	case "queue":
		output = flags.String("output", "", "folder on the server for the results")
		upload = flags.Bool("upload", false, "send local files to the server first")
		flags.Var(&presets, "preset", "preset to use, by ID or name")
	case "presets", "status":
	default:
		return fmt.Errorf("unknown command %q\n%s", command, Usage)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *server == "" {
		return errors.New("give the server's address with --server")
	}
	if command != "queue" && flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}

	name := "REFRAME_API_KEY"
	if command == "worker" {
		name = "REFRAME_WORKER_KEY"
	}
	key := strings.TrimSpace(os.Getenv(name))
	if key == "" {
		return fmt.Errorf("set %s to an API key from the server", name)
	}
	if command == "worker" {
		o := worker.Options{
			Server: *server, Key: key, Cores: *cores,
			FFmpeg: os.Getenv("FFMPEG_PATH"), TempDir: os.Getenv("TEMP_DIR"),
		}
		for _, k := range strings.Split(*kinds, ",") {
			if k = strings.TrimSpace(k); k != "" {
				o.Kinds = append(o.Kinds, k)
			}
		}
		if len(o.Kinds) == 0 {
			return errors.New("--kinds names nothing to convert")
		}
		return worker.Run(ctx, o)
	}

	api, err := remote.NewClient(*server, key)
	if err != nil {
		return err
	}
	if api.Insecure() {
		slog.Warn("the server address is plain http, so the key and your files can be read on the way; use https")
	}
	switch command {
	case "presets":
		return showPresets(ctx, api, out)
	case "status":
		return showStatus(ctx, api, out)
	}
	if *output == "" {
		return errors.New("give a folder on the server with --output")
	}
	if flags.NArg() == 0 {
		return errors.New("name at least one file")
	}
	return queueFiles(ctx, api, out, presets, *output, *upload, flags.Args())
}

// defaults are the settings the web page starts with, for every type.
func defaults() model.Sections {
	return model.Sections{
		Image: model.ImageSection{Enabled: true, Format: "jpeg", FitMode: "fit", PreserveAspect: true, Quality: 90},
		Audio: model.AudioSection{Enabled: true, Codec: "libmp3lame", Bitrate: "320k", Container: "mp3", SkipMatching: true},
		Video: model.VideoSection{
			Enabled: true, VideoCodec: "libx265", AudioCodec: "copy", CRF: "22", Preset: "medium",
			Container: "mkv", KeepExtraStreams: true, SkipMatching: true,
		},
	}
}

// profile combines the named presets, each bringing the types it switches on.
func profile(ctx context.Context, api *remote.Client, names []string) (model.Sections, error) {
	if len(names) == 0 {
		return defaults(), nil
	}
	var all []settings.Preset
	var s model.Sections
	if _, err := api.JSON(ctx, "GET", "presets", nil, nil, &all); err != nil {
		return s, err
	}
	for _, name := range names {
		found := -1
		for i, p := range all {
			if p.ID == name {
				found = i
				break
			}
			if strings.EqualFold(p.Name, name) {
				found = i
			}
		}
		if found < 0 {
			return s, fmt.Errorf("no preset called %q; see reframe presets", name)
		}
		p := all[found].Profile
		if p.Image.Enabled {
			s.Image = p.Image
		}
		if p.Audio.Enabled {
			s.Audio = p.Audio
		}
		if p.Video.Enabled {
			s.Video = p.Video
		}
	}
	return s, nil
}

func queueFiles(ctx context.Context, api *remote.Client, out io.Writer, presets []string, output string, upload bool, files []string) error {
	sections, err := profile(ctx, api, presets)
	if err != nil {
		return err
	}
	if upload {
		// Checked before anything is sent.
		for _, f := range files {
			if info, err := os.Stat(f); err != nil {
				return err
			} else if !info.Mode().IsRegular() {
				return fmt.Errorf("%s is not a file", f)
			}
		}
		sent := make([]string, 0, len(files))
		for _, f := range files {
			fmt.Fprintf(out, "Uploading %s\n", remote.Printable(f))
			remotePath, err := send(ctx, api, f)
			if err != nil {
				return fmt.Errorf("uploading %s: %w", f, err)
			}
			sent = append(sent, remotePath)
		}
		files = sent
	}
	var result struct {
		Queued int `json:"queued"`
	}
	body := map[string]any{"paths": files, "outputMode": model.ModeDirectory, "outputDir": output, "profile": sections}
	if _, err := api.JSON(ctx, "POST", "jobs", nil, body, &result); err != nil {
		return err
	}
	fmt.Fprintf(out, "Queued %d file(s)\n", result.Queued)
	return nil
}

// send uploads one local file and returns where the server put it.
func send(ctx context.Context, api *remote.Client, file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	// The form is built around the file, so it is streamed with a known length.
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	if _, err := mw.CreateFormFile("file", filepath.Base(file)); err != nil {
		return "", err
	}
	head := form.Len()
	if err := mw.Close(); err != nil {
		return "", err
	}
	b := form.Bytes()
	body := io.MultiReader(bytes.NewReader(b[:head]), io.LimitReader(f, info.Size()), bytes.NewReader(b[head:]))
	req, err := api.Request(ctx, "POST", "uploads", nil, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(b)) + info.Size()
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := api.Send(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var saved struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&saved); err != nil || len(saved.Paths) != 1 {
		return "", errors.New("unexpected answer from the server")
	}
	return saved.Paths[0], nil
}

func showPresets(ctx context.Context, api *remote.Client, out io.Writer) error {
	var all []settings.Preset
	if _, err := api.JSON(ctx, "GET", "presets", nil, nil, &all); err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 8, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tTYPES")
	for _, p := range all {
		var kinds []string
		for _, k := range []string{model.KindImage, model.KindAudio, model.KindVideo} {
			if p.Profile.SectionEnabled(k) {
				kinds = append(kinds, k)
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", remote.Printable(p.ID), remote.Printable(p.Name), strings.Join(kinds, ", "))
	}
	return w.Flush()
}

func showStatus(ctx context.Context, api *remote.Client, out io.Writer) error {
	var queue struct {
		Jobs       []store.Job `json:"jobs"`
		Pending    int         `json:"pending"`
		Processing int         `json:"processing"`
		Allowed    bool        `json:"allowed"`
		Reason     string      `json:"reason"`
	}
	if _, err := api.JSON(ctx, "GET", "jobs", nil, nil, &queue); err != nil {
		return err
	}
	var history struct {
		Jobs []store.Job `json:"jobs"`
	}
	if _, err := api.JSON(ctx, "GET", "history", nil, nil, &history); err != nil {
		return err
	}
	fmt.Fprintf(out, "%d converting, %d waiting", queue.Processing, queue.Pending)
	if !queue.Allowed {
		fmt.Fprintf(out, " (%s)", remote.Printable(strings.ReplaceAll(queue.Reason, "_", " ")))
	}
	fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 8, 2, ' ', 0)
	row := func(j store.Job, state string) {
		// The server's paths use forward slashes.
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", j.ID, remote.Printable(state), remote.Printable(path.Base(j.SourcePath)),
			remote.Printable(j.Detail+j.Error))
	}
	for _, j := range queue.Jobs[:min(len(queue.Jobs), 20)] {
		state := j.Status
		if state == model.StatusProcessing {
			state = fmt.Sprintf("%.0f%%", j.Progress)
		}
		row(j, state)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if len(history.Jobs) > 0 {
		fmt.Fprintln(out, "\nRecently finished:")
	}
	for _, j := range history.Jobs[:min(len(history.Jobs), 10)] {
		row(j, j.Status)
	}
	return w.Flush()
}
