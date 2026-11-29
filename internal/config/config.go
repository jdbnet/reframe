// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build server

package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server        ServerConfig        `yaml:"server"`
	Auth          AuthConfig          `yaml:"auth"`
	Database      DatabaseConfig      `yaml:"database"`
	Encoder       EncoderConfig       `yaml:"encoder"`
	Notifications NotificationsConfig `yaml:"notifications"`
	PUID          int                 `yaml:"puid"`
	PGID          int                 `yaml:"pgid"`
	BrowseRoots   []string            `yaml:"browse_roots"`
}

type ServerConfig struct {
	Port       int    `yaml:"port"`
	ListenAddr string `yaml:"listen_addr"`
	TimeZone   string `yaml:"timezone"`
}

type AuthConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type DatabaseConfig struct {
	Driver   string `yaml:"driver"`
	Path     string `yaml:"path"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Name     string `yaml:"name"`
}

type EncoderConfig struct {
	FFmpegPath string `yaml:"ffmpeg_path"`
	TempDir    string `yaml:"temp_dir"`
	Workers    int    `yaml:"workers"`
	Threads    int    `yaml:"threads"`
	MinFreeGB  int    `yaml:"min_free_gb"`
}

type NotificationsConfig struct {
	Events     []string      `yaml:"events"`
	WebhookURL string        `yaml:"webhook_url"`
	Ntfy       NtfyConfig    `yaml:"ntfy"`
	Discord    DiscordConfig `yaml:"discord"`
	Gotify     GotifyConfig  `yaml:"gotify"`
}

type NtfyConfig struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

type DiscordConfig struct {
	WebhookURL string `yaml:"webhook_url"`
}

type GotifyConfig struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

func Load(path string) (*Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if err == nil {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("could not parse config file: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	cfg.Server.Port = envInt(cfg.Server.Port, "REFRAME_PORT")
	cfg.Server.ListenAddr = envStr(cfg.Server.ListenAddr, "REFRAME_LISTEN_ADDR")
	if tz := os.Getenv("TZ"); tz != "" {
		cfg.Server.TimeZone = tz
	}
	if cfg.Server.TimeZone != "" {
		_ = os.Setenv("TZ", cfg.Server.TimeZone)
	}
	cfg.Auth.Username = envStr(cfg.Auth.Username, "REFRAME_AUTH_USER")
	cfg.Auth.Password = envStr(cfg.Auth.Password, "REFRAME_AUTH_PASS")
	cfg.Database.Driver = envStr(cfg.Database.Driver, "REFRAME_DB_DRIVER")
	cfg.Database.Path = envStr(cfg.Database.Path, "REFRAME_DB_PATH")
	cfg.Database.Host = envStr(cfg.Database.Host, "REFRAME_DB_HOST")
	cfg.Database.Port = envInt(cfg.Database.Port, "REFRAME_DB_PORT")
	cfg.Database.User = envStr(cfg.Database.User, "REFRAME_DB_USER")
	cfg.Database.Password = envStr(cfg.Database.Password, "REFRAME_DB_PASS")
	cfg.Database.Name = envStr(cfg.Database.Name, "REFRAME_DB_NAME")
	cfg.Encoder.FFmpegPath = envStr(cfg.Encoder.FFmpegPath, "REFRAME_FFMPEG_PATH")
	cfg.Encoder.TempDir = envStr(cfg.Encoder.TempDir, "REFRAME_ENCODER_TEMP")
	cfg.Encoder.Workers = envInt(cfg.Encoder.Workers, "REFRAME_ENCODER_WORKERS")
	cfg.Encoder.Threads = envInt(cfg.Encoder.Threads, "REFRAME_ENCODER_THREADS")
	cfg.Encoder.MinFreeGB = envInt(cfg.Encoder.MinFreeGB, "REFRAME_ENCODER_MIN_FREE_GB")
	cfg.Notifications.WebhookURL = envStr(cfg.Notifications.WebhookURL, "REFRAME_WEBHOOK_URL")
	cfg.Notifications.Ntfy.URL = envStr(cfg.Notifications.Ntfy.URL, "REFRAME_NTFY_URL")
	cfg.Notifications.Ntfy.Token = envStr(cfg.Notifications.Ntfy.Token, "REFRAME_NTFY_TOKEN")
	cfg.Notifications.Discord.WebhookURL = envStr(cfg.Notifications.Discord.WebhookURL, "REFRAME_DISCORD_WEBHOOK_URL")
	cfg.Notifications.Gotify.URL = envStr(cfg.Notifications.Gotify.URL, "REFRAME_GOTIFY_URL")
	cfg.Notifications.Gotify.Token = envStr(cfg.Notifications.Gotify.Token, "REFRAME_GOTIFY_TOKEN")
	if events := os.Getenv("REFRAME_NOTIFY_EVENTS"); events != "" {
		cfg.Notifications.Events = splitCSV(events)
	}
	if roots := os.Getenv("REFRAME_BROWSE_ROOTS"); roots != "" {
		cfg.BrowseRoots = splitCSV(roots)
	}
	cfg.PUID = envInt(cfg.PUID, "PUID")
	cfg.PGID = envInt(cfg.PGID, "PGID")
	applyDefaults(&cfg)
	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.ListenAddr == "" {
		cfg.Server.ListenAddr = "0.0.0.0"
	}
	cfg.Database.Driver = normalizeDriver(cfg.Database.Driver, cfg.Database.Host)
	if cfg.Database.Driver == "sqlite" && cfg.Database.Path == "" {
		cfg.Database.Path = "reframe.db"
	}
	if cfg.Database.Driver == "mysql" && cfg.Database.Port <= 0 {
		cfg.Database.Port = 3306
	}
	if cfg.Encoder.TempDir == "" {
		cfg.Encoder.TempDir = "/tmp/reframe"
	}
	if cfg.Encoder.Workers <= 0 {
		cfg.Encoder.Workers = 1
	}
	if cfg.Encoder.Workers > 16 {
		cfg.Encoder.Workers = 16
	}
	if cfg.Encoder.Threads < 0 {
		cfg.Encoder.Threads = 0
	}
	if cfg.Encoder.Threads > 256 {
		cfg.Encoder.Threads = 256
	}
	if cfg.Encoder.MinFreeGB <= 0 {
		cfg.Encoder.MinFreeGB = 5
	}
	if cfg.PUID <= 0 {
		cfg.PUID = 1000
	}
	if cfg.PGID <= 0 {
		cfg.PGID = 1000
	}
	if len(cfg.Notifications.Events) == 0 {
		cfg.Notifications.Events = []string{"success", "skip", "failed"}
	}
}

func normalizeDriver(driver, host string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "sqlite", "sqlite3":
		return "sqlite"
	case "mysql", "mariadb":
		return "mysql"
	}
	if host != "" {
		return "mysql"
	}
	return "sqlite"
}

func (c DatabaseConfig) MySQLDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&loc=UTC&charset=utf8mb4",
		c.User, c.Password, c.Host, c.Port, c.Name)
}

func envStr(current, key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return current
}

func envInt(current int, key string) int {
	v := os.Getenv(key)
	if v == "" {
		return current
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return current
	}
	return n
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func ListenAddr(cfg *Config) string {
	return fmt.Sprintf("%s:%d", cfg.Server.ListenAddr, cfg.Server.Port)
}
