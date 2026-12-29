package server

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jdbnet/reframe/internal/encoder"
	"github.com/jdbnet/reframe/internal/jobs"
	"github.com/jdbnet/reframe/internal/model"
	"github.com/jdbnet/reframe/internal/notify"
	"github.com/jdbnet/reframe/internal/runner"
	"github.com/jdbnet/reframe/internal/settings"
	"github.com/jdbnet/reframe/internal/store"
)

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	ch, cancel := s.d.Hub.Subscribe()
	defer cancel()
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	_ = rc.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Event, msg.Data)
		case <-ping.C:
			// A session that has ended stops receiving.
			if _, ok := s.auth.User(r); !ok {
				return
			}
			_, err = fmt.Fprint(w, ": ping\n\n")
		}
		if err != nil || rc.Flush() != nil {
			return
		}
	}
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	list, err := s.d.Store.Queue()
	if err != nil {
		serverError(w, r, err)
		return
	}
	pending, processing, err := s.d.Store.Counts()
	if err != nil {
		serverError(w, r, err)
		return
	}
	allowed, reason := s.d.Queue.Allowed()
	writeJSON(w, http.StatusOK, map[string]any{
		"jobs": list, "pending": pending, "processing": processing,
		"queue": s.d.Settings.Queue(), "allowed": allowed, "reason": reason,
	})
}

func (s *Server) createJobs(w http.ResponseWriter, r *http.Request) {
	var req jobs.Request
	if !readJSON(w, r, &req) {
		return
	}
	if _, ok := apiKey(r); ok && req.OutputMode == model.ModeOverwrite {
		writeError(w, http.StatusForbidden, "API keys cannot replace originals")
		return
	}
	n, err := s.d.Jobs.Enqueue(req)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.changed()
	writeJSON(w, http.StatusOK, map[string]int{"queued": n})
}

// changed tells open pages and the dispatcher that the queue is different.
func (s *Server) changed() {
	s.d.Hub.Publish("queue", nil)
	s.d.Queue.Trigger()
}

func (s *Server) clearQueue(w http.ResponseWriter, r *http.Request) {
	if err := s.d.Store.ClearPending(); err != nil {
		serverError(w, r, err)
		return
	}
	s.changed()
	done(w)
}

func (s *Server) jobAction(w http.ResponseWriter, r *http.Request, action func(int64) error) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := action(id); err != nil {
		fail(w, r, err)
		return
	}
	s.changed()
	done(w)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	s.jobAction(w, r, s.d.Queue.Cancel)
}

func (s *Server) bumpJob(w http.ResponseWriter, r *http.Request) {
	s.jobAction(w, r, s.d.Store.Bump)
}

func (s *Server) requeueJob(w http.ResponseWriter, r *http.Request) {
	s.jobAction(w, r, func(id int64) error {
		_, err := s.d.Jobs.Requeue(id)
		return err
	})
}

// bulkJobs applies one action to several jobs. Jobs that have moved on in the meantime are
// left alone.
func (s *Server) bulkJobs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Action string  `json:"action"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	action := map[string]func(int64) error{"cancel": s.d.Queue.Cancel, "bump": s.d.Store.Bump}[body.Action]
	if action == nil || len(body.IDs) == 0 || len(body.IDs) > 500 {
		writeError(w, http.StatusBadRequest, "choose up to 500 jobs and an action")
		return
	}
	// Each bump goes to the front, so the last one first keeps their order.
	if body.Action == "bump" {
		slices.Reverse(body.IDs)
	}
	n := 0
	for _, id := range body.IDs {
		err := action(id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		n++
	}
	s.changed()
	writeJSON(w, http.StatusOK, map[string]int{"changed": n})
}

// retryFailed queues every failed file again. Files that have since gone are passed over.
func (s *Server) retryFailed(w http.ResponseWriter, r *http.Request) {
	failed, err := s.d.Store.FailedLatest(2000)
	if err != nil {
		serverError(w, r, err)
		return
	}
	n := 0
	for _, job := range failed {
		if _, err := s.d.Jobs.Requeue(job.ID); err != nil {
			var bad settings.Invalid
			if errors.As(err, &bad) {
				continue
			}
			fail(w, r, err)
			return
		}
		n++
	}
	s.changed()
	writeJSON(w, http.StatusOK, map[string]int{"queued": n})
}

func (s *Server) putQueue(w http.ResponseWriter, r *http.Request) {
	var q settings.Queue
	if !readJSON(w, r, &q) {
		return
	}
	if err := s.d.Settings.SaveQueue(q); err != nil {
		fail(w, r, err)
		return
	}
	s.changed()
	done(w)
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind    string         `json:"kind"`
		Profile model.Sections `json:"profile"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Profile.Image.Enabled = false
	body.Profile.Audio.Enabled = body.Kind == model.KindAudio
	body.Profile.Video.Enabled = body.Kind == model.KindVideo
	if err := body.Profile.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The command is shown for a made-up file with one of each kind of track.
	sample := encoder.Media{Duration: 600, Streams: []encoder.Stream{
		{Index: 0, Type: "video", Codec: "h264", Width: 3840, Height: 2160, FPS: 30, PixFmt: "yuv420p"},
		{Index: 1, Type: "audio", Codec: "aac", Channels: 2, Language: "eng"},
		{Index: 2, Type: "subtitle", Codec: "subrip", Language: "eng"},
	}}
	threads := s.d.Settings.Engine().Cores
	out := "output" + jobs.OutputExt(body.Kind, body.Profile)
	var plan encoder.Plan
	var err error
	if body.Kind == model.KindAudio {
		plan, err = encoder.Audio("input", out, sample, runner.AudioOptions(body.Profile.Audio, threads))
	} else {
		plan, err = encoder.Video("input", out, sample, runner.VideoOptions(body.Profile.Video, threads))
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"command": "ffmpeg " + strings.Join(plan.Args, " ")})
}

func (s *Server) hardware(w http.ResponseWriter, _ *http.Request) {
	list := s.d.Hardware.Available()
	if list == nil {
		list = []encoder.Hardware{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil || page < 1 || page > 1_000_000 {
		page = 1
	}
	const size = 50
	list, total, err := s.d.Store.History(store.HistoryFilter{
		Status: q.Get("status"), Kind: q.Get("kind"), Query: q.Get("q"), Page: page, Size: size,
	})
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": list, "total": total, "page": page, "size": size})
}

func (s *Server) clearHistory(w http.ResponseWriter, r *http.Request) {
	if err := s.d.Store.ClearHistory(); err != nil {
		serverError(w, r, err)
		return
	}
	done(w)
}

func (s *Server) deleteHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.d.Store.DeleteHistory(id); err != nil {
		serverError(w, r, err)
		return
	}
	done(w)
}

type totals struct {
	Success   int   `json:"success"`
	Skipped   int   `json:"skipped"`
	Failed    int   `json:"failed"`
	Cancelled int   `json:"cancelled"`
	Saved     int64 `json:"saved"`
	Original  int64 `json:"original"`
	Seconds   int64 `json:"seconds"`
}

func (t *totals) add(o store.Outcome) {
	switch o.Status {
	case model.StatusSuccess:
		t.Success++
		t.Saved += o.OriginalSize - o.OutputSize
		t.Original += o.OriginalSize
		t.Seconds += (o.FinishedAt - o.StartedAt) / 1000
	case model.StatusSkipped:
		t.Skipped++
	case model.StatusFailed:
		t.Failed++
	case model.StatusCancelled:
		t.Cancelled++
	}
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 0 || days > 3650 {
		days = 30
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	since := int64(0) // 0 days means all time
	if days > 0 {
		since = today.AddDate(0, 0, -(days - 1)).UnixMilli()
	}
	outcomes, err := s.d.Store.Outcomes(since)
	if err != nil {
		serverError(w, r, err)
		return
	}
	type day struct {
		Date string `json:"date"`
		totals
	}
	var all totals
	kinds := map[string]*totals{model.KindImage: {}, model.KindAudio: {}, model.KindVideo: {}}
	byDay := map[string]*day{}
	for i := 0; i < days; i++ {
		d := today.AddDate(0, 0, -i).Format(time.DateOnly)
		byDay[d] = &day{Date: d}
	}
	for _, o := range outcomes {
		all.add(o)
		if k := kinds[o.Kind]; k != nil {
			k.add(o)
		}
		d := time.UnixMilli(o.FinishedAt).Format(time.DateOnly)
		if byDay[d] == nil {
			byDay[d] = &day{Date: d}
		}
		byDay[d].add(o)
	}
	series := make([]*day, 0, len(byDay))
	for _, d := range byDay {
		series = append(series, d)
	}
	sort.Slice(series, func(i, j int) bool { return series[i].Date < series[j].Date })
	writeJSON(w, http.StatusOK, map[string]any{"totals": all, "kinds": kinds, "days": series})
}

func (s *Server) logLines(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.d.Logs.Entries())
}

func (s *Server) listFolders(w http.ResponseWriter, r *http.Request) {
	list, err := s.d.Store.Folders()
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) saveFolder(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in jobs.FolderInput
	if !readJSON(w, r, &in) {
		return
	}
	folder, err := s.d.Jobs.SaveFolder(id, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	if in.NewOnly && r.Method == http.MethodPost {
		if err := s.d.Watcher.Baseline(folder); err != nil {
			// Better no folder than one that converts what it was told to leave.
			_ = s.d.Store.DeleteFolder(folder.ID)
			serverError(w, r, err)
			return
		}
	}
	s.d.Watcher.Reload()
	if r.Method == http.MethodPost && !in.NewOnly && folder.Enabled {
		s.d.Watcher.ScanSoon(folder.ID)
	}
	writeJSON(w, http.StatusOK, folder)
}

func (s *Server) deleteFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.d.Store.DeleteFolder(id); err != nil {
		serverError(w, r, err)
		return
	}
	s.d.Watcher.Reload()
	s.changed()
	done(w)
}

func (s *Server) enableFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	folder, err := s.d.Store.Folder(id)
	if err == nil {
		folder.Enabled = body.Enabled
		err = s.d.Store.SaveFolder(&folder)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	s.d.Watcher.Reload()
	done(w)
}

func (s *Server) scanFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	folder, err := s.d.Store.Folder(id)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !folder.Enabled {
		writeError(w, http.StatusBadRequest, "turn the folder on before scanning it")
		return
	}
	queued, waiting, err := s.d.Watcher.Scan(id, r.URL.Query().Get("force") == "true")
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"queued": queued, "waiting": waiting})
}

func (s *Server) forgetFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.d.Store.Forget(id); err != nil {
		serverError(w, r, err)
		return
	}
	s.d.Watcher.Reload()
	done(w)
}

// notificationView never carries a saved secret back to the browser.
type notificationView struct {
	Events         []string `json:"events"`
	GotifyURL      string   `json:"gotifyUrl"`
	HasWebhookURL  bool     `json:"hasWebhookUrl"`
	HasDiscordURL  bool     `json:"hasDiscordUrl"`
	HasNtfyURL     bool     `json:"hasNtfyUrl"`
	HasNtfyToken   bool     `json:"hasNtfyToken"`
	HasGotifyToken bool     `json:"hasGotifyToken"`
}

func view(o notify.Options) notificationView {
	return notificationView{
		Events: o.Events, GotifyURL: o.GotifyURL,
		HasWebhookURL: o.WebhookURL != "", HasDiscordURL: o.DiscordURL != "", HasNtfyURL: o.NtfyURL != "",
		HasNtfyToken: o.NtfyToken != "", HasGotifyToken: o.GotifyToken != "",
	}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	o, err := s.d.Settings.Notifications()
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"engine": s.d.Settings.Engine(), "notifications": view(o),
		"cpuCount": runtime.NumCPU(), "ffmpegPath": s.config.FFmpegPath, "tempDir": s.config.TempDir,
	})
}

func (s *Server) putEngine(w http.ResponseWriter, r *http.Request) {
	e := s.d.Settings.Engine() // anything left out keeps its value
	if !readJSON(w, r, &e) {
		return
	}
	if err := s.d.Settings.SaveEngine(e); err != nil {
		fail(w, r, err)
		return
	}
	s.d.Queue.Trigger()
	done(w)
}

func (s *Server) putNotifications(w http.ResponseWriter, r *http.Request) {
	var u settings.NotificationUpdate
	if !readJSON(w, r, &u) {
		return
	}
	if err := s.d.Settings.SaveNotifications(u); err != nil {
		fail(w, r, err)
		return
	}
	done(w)
}

func (s *Server) pick(w http.ResponseWriter, r *http.Request) {
	if s.d.Desktop == nil || s.d.Desktop.Pick == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var body struct {
		Directory bool `json:"directory"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	path, err := s.d.Desktop.Pick(body.Directory)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}
