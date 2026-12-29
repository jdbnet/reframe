// Package store reads and writes jobs, watch folders and what the folders have seen.
package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/jdbnet/reframe/internal/model"
)

var ErrNotFound = errors.New("not found")

type Store struct{ DB *sqlx.DB }

// Job is one file to convert. Times are Unix milliseconds, zero when unset.
type Job struct {
	ID           int64   `db:"id" json:"id"`
	Kind         string  `db:"kind" json:"kind"`
	Status       string  `db:"status" json:"status"`
	Priority     int64   `db:"priority" json:"priority"`
	SourcePath   string  `db:"source_path" json:"sourcePath"`
	OutputPath   string  `db:"output_path" json:"outputPath"` // where it should go
	ResultPath   string  `db:"result_path" json:"resultPath"` // where it actually went
	OutputMode   string  `db:"output_mode" json:"outputMode"`
	FolderID     *int64  `db:"folder_id" json:"folderId,omitempty"`
	Settings     string  `db:"settings" json:"-"`
	Force        bool    `db:"force_run" json:"force"`
	OriginalSize int64   `db:"original_size" json:"originalSize"`
	OutputSize   int64   `db:"output_size" json:"outputSize"`
	Progress     float64 `db:"progress" json:"progress"`
	Detail       string  `db:"detail" json:"detail"`
	Error        string  `db:"error" json:"error"`
	Command      string  `db:"command" json:"command"`
	CreatedAt    int64   `db:"created_at" json:"createdAt"`
	StartedAt    int64   `db:"started_at" json:"startedAt"`
	FinishedAt   int64   `db:"finished_at" json:"finishedAt"`
}

func (j Job) Sections() (s model.Sections, err error) {
	err = json.Unmarshal([]byte(j.Settings), &s)
	return s, err
}

func Now() int64 { return time.Now().UnixMilli() }

const jobColumns = `kind, status, priority, source_path, output_path, result_path, output_mode, folder_id, settings,
	force_run, original_size, output_size, progress, detail, error, command, created_at, started_at, finished_at`

func (s Store) CreateJob(j *Job) error {
	if j.CreatedAt == 0 {
		j.CreatedAt = Now()
	}
	res, err := s.DB.NamedExec(`INSERT INTO jobs (`+jobColumns+`) VALUES (:kind, :status, :priority, :source_path,
		:output_path, :result_path, :output_mode, :folder_id, :settings, :force_run, :original_size, :output_size,
		:progress, :detail, :error, :command, :created_at, :started_at, :finished_at)`, j)
	if err != nil {
		return err
	}
	j.ID, err = res.LastInsertId()
	return err
}

func (s Store) Job(id int64) (Job, error) {
	var j Job
	err := s.DB.Get(&j, `SELECT * FROM jobs WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

// Queue returns running jobs, then waiting ones in the order they will run.
func (s Store) Queue() ([]Job, error) {
	jobs := []Job{}
	err := s.DB.Select(&jobs, `SELECT * FROM jobs WHERE status IN (?, ?)
		ORDER BY CASE status WHEN 'processing' THEN 0 ELSE 1 END, priority DESC, id LIMIT 500`,
		model.StatusProcessing, model.StatusPending)
	return jobs, err
}

func (s Store) Counts() (pending, processing int, err error) {
	if err = s.DB.Get(&pending, `SELECT COUNT(*) FROM jobs WHERE status = ?`, model.StatusPending); err != nil {
		return
	}
	err = s.DB.Get(&processing, `SELECT COUNT(*) FROM jobs WHERE status = ?`, model.StatusProcessing)
	return
}

// Claim marks the next waiting job of one of the kinds as processing. ok is false when there
// is none.
func (s Store) Claim(kinds ...string) (Job, bool, error) {
	var j Job
	query, args, err := sqlx.In(`SELECT * FROM jobs WHERE status = ? AND kind IN (?) ORDER BY priority DESC, id LIMIT 1`, model.StatusPending, kinds)
	if err != nil {
		return j, false, err
	}
	err = s.DB.Get(&j, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return j, false, nil
	}
	if err != nil {
		return j, false, err
	}
	now := Now()
	res, err := s.DB.Exec(`UPDATE jobs SET status = ?, started_at = ? WHERE id = ? AND status = ?`,
		model.StatusProcessing, now, j.ID, model.StatusPending)
	if err != nil {
		return j, false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return j, false, nil
	}
	j.Status, j.StartedAt = model.StatusProcessing, now
	return j, true, nil
}

func (s Store) SetProgress(id int64, progress float64) error {
	_, err := s.DB.Exec(`UPDATE jobs SET progress = ? WHERE id = ?`, progress, id)
	return err
}

func (s Store) SaveResult(j Job) error {
	_, err := s.DB.NamedExec(`UPDATE jobs SET status = :status, result_path = :result_path, original_size = :original_size,
		output_size = :output_size, progress = :progress, detail = :detail, error = :error, command = :command,
		started_at = :started_at, finished_at = :finished_at WHERE id = :id`, j)
	return err
}

// FailedLatest lists jobs that failed and have not been tried again since.
func (s Store) FailedLatest(limit int) ([]Job, error) {
	jobs := []Job{}
	err := s.DB.Select(&jobs, `SELECT * FROM jobs j WHERE status = ? AND NOT EXISTS
		(SELECT 1 FROM jobs k WHERE k.source_path = j.source_path AND k.id > j.id) ORDER BY id LIMIT ?`,
		model.StatusFailed, limit)
	return jobs, err
}

// ResetProcessing puts interrupted jobs back in the queue.
func (s Store) ResetProcessing() error {
	_, err := s.DB.Exec(`UPDATE jobs SET status = ?, progress = 0, started_at = 0 WHERE status = ?`,
		model.StatusPending, model.StatusProcessing)
	return err
}

func (s Store) DeletePending(id int64) (bool, error) {
	res, err := s.DB.Exec(`DELETE FROM jobs WHERE id = ? AND status = ?`, id, model.StatusPending)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s Store) ClearPending() error {
	_, err := s.DB.Exec(`DELETE FROM jobs WHERE status = ?`, model.StatusPending)
	return err
}

// Bump moves a waiting job to the front of the queue.
func (s Store) Bump(id int64) error {
	var top int64
	if err := s.DB.Get(&top, `SELECT COALESCE(MAX(priority), 0) FROM jobs WHERE status = ?`, model.StatusPending); err != nil {
		return err
	}
	res, err := s.DB.Exec(`UPDATE jobs SET priority = ? WHERE id = ? AND status = ?`, top+1, id, model.StatusPending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// HasActive reports whether a file is already waiting or running.
func (s Store) HasActive(source string) (bool, error) {
	var n int
	err := s.DB.Get(&n, `SELECT COUNT(*) FROM jobs WHERE status IN (?, ?) AND source_path = ?`,
		model.StatusPending, model.StatusProcessing, source)
	return n > 0, err
}

type HistoryFilter struct {
	Status, Kind, Query string
	Page, Size          int
}

const finished = `status IN ('success', 'skipped', 'failed', 'cancelled')`

func (s Store) History(f HistoryFilter) ([]Job, int, error) {
	where, args := []string{finished}, []any{}
	if f.Status != "" {
		where, args = append(where, `status = ?`), append(args, f.Status)
	}
	if f.Kind != "" {
		where, args = append(where, `kind = ?`), append(args, f.Kind)
	}
	if f.Query != "" {
		escaped := strings.NewReplacer(`!`, `!!`, `%`, `!%`, `_`, `!_`).Replace(strings.ToLower(f.Query))
		where, args = append(where, `LOWER(source_path) LIKE ? ESCAPE '!'`), append(args, "%"+escaped+"%")
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.DB.Get(&total, `SELECT COUNT(*) FROM jobs WHERE `+clause, args...); err != nil {
		return nil, 0, err
	}
	jobs := []Job{}
	err := s.DB.Select(&jobs, `SELECT * FROM jobs WHERE `+clause+` ORDER BY finished_at DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, f.Size, (f.Page-1)*f.Size)...)
	return jobs, total, err
}

func (s Store) DeleteHistory(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM jobs WHERE id = ? AND `+finished, id)
	return err
}

func (s Store) ClearHistory() error {
	_, err := s.DB.Exec(`DELETE FROM jobs WHERE ` + finished)
	return err
}

// Outcome is the part of a finished job the reports need.
type Outcome struct {
	Kind         string `db:"kind"`
	Status       string `db:"status"`
	OriginalSize int64  `db:"original_size"`
	OutputSize   int64  `db:"output_size"`
	StartedAt    int64  `db:"started_at"`
	FinishedAt   int64  `db:"finished_at"`
}

func (s Store) Outcomes(since int64) ([]Outcome, error) {
	out := []Outcome{}
	err := s.DB.Select(&out, `SELECT kind, status, original_size, output_size, started_at, finished_at FROM jobs
		WHERE `+finished+` AND finished_at >= ?`, since)
	return out, err
}

// Folder is a watched directory and what to do with files that appear in it.
type Folder struct {
	ID         int64          `db:"id" json:"id"`
	Path       string         `db:"path" json:"path"`
	Enabled    bool           `db:"enabled" json:"enabled"`
	OutputMode string         `db:"output_mode" json:"outputMode"`
	OutputDir  string         `db:"output_dir" json:"outputDir"`
	Profile    string         `db:"profile" json:"-"`
	CreatedAt  int64          `db:"created_at" json:"createdAt"`
	Sections   model.Sections `db:"-" json:"profile"`
}

func (f *Folder) decode() error { return json.Unmarshal([]byte(f.Profile), &f.Sections) }

func (s Store) Folders() ([]Folder, error) {
	folders := []Folder{}
	if err := s.DB.Select(&folders, `SELECT * FROM folders ORDER BY path`); err != nil {
		return nil, err
	}
	for i := range folders {
		if err := folders[i].decode(); err != nil {
			return nil, err
		}
	}
	return folders, nil
}

func (s Store) Folder(id int64) (Folder, error) {
	var f Folder
	err := s.DB.Get(&f, `SELECT * FROM folders WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	if err != nil {
		return f, err
	}
	return f, f.decode()
}

// SaveFolder inserts when ID is zero and otherwise updates that row.
func (s Store) SaveFolder(f *Folder) error {
	b, err := json.Marshal(f.Sections)
	if err != nil {
		return err
	}
	f.Profile = string(b)
	if f.ID != 0 {
		_, err = s.DB.NamedExec(`UPDATE folders SET path = :path, enabled = :enabled, output_mode = :output_mode,
			output_dir = :output_dir, profile = :profile WHERE id = :id`, f)
		return err
	}
	f.CreatedAt = Now()
	res, err := s.DB.NamedExec(`INSERT INTO folders (path, enabled, output_mode, output_dir, profile, created_at)
		VALUES (:path, :enabled, :output_mode, :output_dir, :profile, :created_at)`, f)
	if err != nil {
		return err
	}
	f.ID, err = res.LastInsertId()
	return err
}

// DeleteFolder removes a folder, its waiting jobs and its memory of files.
func (s Store) DeleteFolder(id int64) error {
	for _, q := range []string{
		`DELETE FROM jobs WHERE folder_id = ? AND status = 'pending'`,
		`DELETE FROM seen WHERE folder_id = ?`,
		`DELETE FROM folders WHERE id = ?`,
	} {
		if _, err := s.DB.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}

func pathHash(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:])
}

// Seen reports whether the folder has handled this exact version of the file.
func (s Store) Seen(folderID int64, path string, size, mtime int64) (bool, error) {
	var n int
	err := s.DB.Get(&n, `SELECT COUNT(*) FROM seen WHERE folder_id = ? AND path_hash = ? AND size = ? AND mtime = ?`,
		folderID, pathHash(path), size, mtime)
	return n > 0, err
}

func (s Store) MarkSeen(folderID int64, path string, size, mtime int64) error {
	_, err := s.DB.Exec(`REPLACE INTO seen (folder_id, path_hash, path, size, mtime) VALUES (?, ?, ?, ?, ?)`,
		folderID, pathHash(path), path, size, mtime)
	return err
}

func (s Store) Forget(folderID int64) error {
	_, err := s.DB.Exec(`DELETE FROM seen WHERE folder_id = ?`, folderID)
	return err
}
