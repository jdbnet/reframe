// Package config reads the app's settings from the environment (and .env in development).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	SQLite  = "sqlite"
	MariaDB = "mariadb"
)

type Config struct {
	Port    int
	DataDir string

	DBDriver   string
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string

	AdminUsername string
	AdminPassword string
	AuthDisabled  bool
	// TrustProxy takes the client address from X-Forwarded-For. Only set it behind a reverse proxy.
	TrustProxy bool

	// MediaRoots are the folders the web UI may read and write.
	MediaRoots []string
	FFmpegPath string
	TempDir    string
	// AllowedHosts are extra host names accepted when there is no login.
	AllowedHosts []string
	MaxUploadMB  int
	// Desktop is set by the desktop build, never from the environment.
	Desktop bool
}

// Load reads .env if there is one (real environment variables win) and validates the result.
func Load() (Config, error) {
	_ = godotenv.Load()

	c := Config{
		DataDir:       env("DATA_DIR", "./data"),
		DBDriver:      env("DB_DRIVER", SQLite),
		DBHost:        env("DB_HOST", "127.0.0.1"),
		DBUser:        env("DB_USER", "reframe"),
		DBPassword:    env("DB_PASSWORD", ""),
		DBName:        env("DB_NAME", "reframe"),
		AdminUsername: env("ADMIN_USERNAME", "admin"),
		AdminPassword: env("ADMIN_PASSWORD", ""),
		FFmpegPath:    env("FFMPEG_PATH", "ffmpeg"),
		MediaRoots:    list(os.Getenv("MEDIA_ROOTS")),
		AllowedHosts:  list(os.Getenv("ALLOWED_HOSTS")),
	}

	var err error
	if c.Port, err = envInt("PORT", 8080); err != nil {
		return c, err
	}
	if c.DBPort, err = envInt("DB_PORT", 3306); err != nil {
		return c, err
	}
	if c.AuthDisabled, err = envBool("AUTH_DISABLED"); err != nil {
		return c, err
	}
	if c.TrustProxy, err = envBool("TRUST_PROXY"); err != nil {
		return c, err
	}

	if c.MaxUploadMB, err = envInt("MAX_UPLOAD_MB", 4096); err != nil {
		return c, err
	}
	if c.DataDir, err = filepath.Abs(c.DataDir); err != nil {
		return c, err
	}
	c.TempDir = env("TEMP_DIR", filepath.Join(c.DataDir, "tmp"))
	for i, root := range c.MediaRoots {
		if c.MediaRoots[i], err = filepath.Abs(root); err != nil {
			return c, err
		}
	}

	if c.DBDriver != SQLite && c.DBDriver != MariaDB {
		return c, fmt.Errorf("DB_DRIVER must be %q or %q, not %q", SQLite, MariaDB, c.DBDriver)
	}
	if !c.AuthDisabled && c.AdminPassword == "" {
		return c, errors.New("ADMIN_PASSWORD is required (or set AUTH_DISABLED=true to run without a login)")
	}
	return c, nil
}

func list(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number, not %q", key, v)
	}
	return n, nil
}

func envBool(key string) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, not %q", key, v)
	}
	return b, nil
}
