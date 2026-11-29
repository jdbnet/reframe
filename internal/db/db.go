// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/jdbnet/reframe/internal/model"
)

type WatchFolder struct {
	ID         uint               `gorm:"primaryKey" json:"id"`
	Path       string             `gorm:"uniqueIndex;not null" json:"path"`
	Enabled    bool               `json:"enabled"`
	OutputMode string             `json:"output_mode"`
	OutputDir  string             `json:"output_dir"`
	Image      model.ImageSection `gorm:"embedded;embeddedPrefix:image_" json:"image"`
	Audio      model.AudioSection `gorm:"embedded;embeddedPrefix:audio_" json:"audio"`
	Video      model.VideoSection `gorm:"embedded;embeddedPrefix:video_" json:"video"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

func (f WatchFolder) Sections() model.Sections {
	return model.Sections{Image: f.Image, Audio: f.Audio, Video: f.Video}
}

type Job struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Kind          string     `json:"kind"`
	SourcePath    string     `gorm:"index" json:"source_path"`
	OutputPath    string     `gorm:"index" json:"output_path"`
	OutputMode    string     `json:"output_mode"`
	Root          string     `json:"root"`
	SettingsJSON  string     `json:"-"`
	WatchFolderID *uint      `gorm:"index" json:"watch_folder_id,omitempty"`
	Status        string     `gorm:"index" json:"status"`
	Priority      int        `json:"priority"`
	OriginalSize  int64      `json:"original_size"`
	OutputSize    int64      `json:"output_size"`
	Error         string     `json:"error,omitempty"`
	Detail        string     `json:"detail,omitempty"`
	Progress      float64    `json:"progress"`
	Force         bool       `json:"force"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
}

func (j Job) Sections() (model.Sections, error) {
	var s model.Sections
	if j.SettingsJSON == "" {
		return s, nil
	}
	err := json.Unmarshal([]byte(j.SettingsJSON), &s)
	return s, err
}

func (j *Job) SetSections(s model.Sections) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	j.SettingsJSON = string(b)
	return nil
}

type Setting struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func OpenSQLite(path string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(8000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	if err := gdb.AutoMigrate(&WatchFolder{}, &Job{}, &Setting{}); err != nil {
		return nil, err
	}
	return gdb, nil
}

func Open(driver, sqlitePath, mysqlDSN string) (*gorm.DB, error) {
	switch driver {
	case "", "sqlite", "sqlite3":
		if sqlitePath == "" {
			return nil, fmt.Errorf("sqlite path is required")
		}
		return OpenSQLite(sqlitePath)
	case "mysql", "mariadb":
		return openMySQL(mysqlDSN)
	default:
		return nil, fmt.Errorf("unknown database driver %q", driver)
	}
}

func GetSetting(gdb *gorm.DB, key, fallback string) string {
	var s Setting
	if err := gdb.First(&s, "key = ?", key).Error; err != nil {
		return fallback
	}
	if s.Value == "" {
		return fallback
	}
	return s.Value
}

func SetSetting(gdb *gorm.DB, key, value string) error {
	return gdb.Save(&Setting{Key: key, Value: value}).Error
}

func ClaimNext(gdb *gorm.DB) (*Job, bool, error) {
	var job Job
	err := gdb.Where("status = ?", model.StatusPending).Order("priority DESC, created_at ASC").First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	now := time.Now()
	res := gdb.Model(&Job{}).Where("id = ? AND status = ?", job.ID, model.StatusPending).Updates(map[string]any{
		"status":     model.StatusProcessing,
		"started_at": now,
	})
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected != 1 {
		return nil, false, nil
	}
	job.Status = model.StatusProcessing
	job.StartedAt = &now
	return &job, true, nil
}

func SourceKnown(gdb *gorm.DB, watchID uint, path string, includeTerminal bool) (bool, error) {
	q := gdb.Model(&Job{}).Where("watch_folder_id = ? AND source_path = ?", watchID, path)
	if !includeTerminal {
		q = q.Where("status IN ?", []string{model.StatusPending, model.StatusProcessing})
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

func OutputKnown(gdb *gorm.DB, watchID uint, path string) (bool, error) {
	var n int64
	err := gdb.Model(&Job{}).Where(
		"watch_folder_id = ? AND output_path = ? AND output_path <> source_path",
		watchID, path,
	).Count(&n).Error
	return n > 0, err
}

func MarkInterrupted(gdb *gorm.DB) error {
	return gdb.Model(&Job{}).Where("status = ?", model.StatusProcessing).Updates(map[string]any{
		"status":      model.StatusFailed,
		"error":       "Interrupted by server restart",
		"finished_at": time.Now(),
	}).Error
}

func ClearHistory(gdb *gorm.DB, watchID uint) error {
	return gdb.Where("watch_folder_id = ? AND status IN ?", watchID, []string{model.StatusSuccess, model.StatusSkipped, model.StatusFailed}).Delete(&Job{}).Error
}
