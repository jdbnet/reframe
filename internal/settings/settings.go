// Package settings stores what can be changed from the Settings and Queue pages.
package settings

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/jmoiron/sqlx"

	"github.com/jdbnet/reframe/internal/database"
	"github.com/jdbnet/reframe/internal/notify"
)

type Engine struct {
	// Workers is how many videos convert at once; audio and images have their own counts.
	Workers      int `json:"workers"`
	AudioWorkers int `json:"audioWorkers"`
	ImageWorkers int `json:"imageWorkers"`
	// Cores is how many CPU cores encoding may use between all jobs; 0 means all of them.
	Cores     int `json:"cores"`
	MinFreeGB int `json:"minFreeGb"`
}

type Queue struct {
	Paused      bool   `json:"paused"`
	WindowStart string `json:"windowStart"`
	WindowEnd   string `json:"windowEnd"`
}

type Store struct {
	db  *sqlx.DB
	box cipher.AEAD
	mu  sync.Mutex
}

// Open reads, or creates, the key that encrypts notification addresses and tokens.
func Open(db *sqlx.DB, dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, "secret.key")
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		err = os.WriteFile(path, key, 0o600)
	}
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, box: box}, nil
}

func (s *Store) load(name string, into any) error {
	raw, err := database.Setting(s.db, name)
	if err != nil || raw == "" {
		return err
	}
	return json.Unmarshal([]byte(raw), into)
}

func (s *Store) save(name string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return database.SetSetting(s.db, name, string(b))
}

func (s *Store) Engine() Engine {
	e := Engine{Workers: 1, AudioWorkers: 2, ImageWorkers: 2, MinFreeGB: 5}
	_ = s.load("engine", &e)
	return e
}

func (s *Store) SaveEngine(e Engine) error {
	for _, n := range []int{e.Workers, e.AudioWorkers, e.ImageWorkers} {
		if n < 1 || n > 16 {
			return Invalid("files at once must be between 1 and 16")
		}
	}
	if e.Cores < 0 || e.Cores > 1024 {
		return Invalid("CPU cores must be 0 (all) or more")
	}
	if e.MinFreeGB < 0 || e.MinFreeGB > 100000 {
		return Invalid("free space must be 0 GB or more")
	}
	return s.save("engine", e)
}

// Queue reports a paused queue if it cannot be read, so nothing runs by accident.
func (s *Store) Queue() Queue {
	var q Queue
	if err := s.load("queue", &q); err != nil {
		return Queue{Paused: true}
	}
	return q
}

var clock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *Store) SaveQueue(q Queue) error {
	if (q.WindowStart == "") != (q.WindowEnd == "") {
		return Invalid("set both window times, or neither")
	}
	if q.WindowStart != "" && (!clock.MatchString(q.WindowStart) || !clock.MatchString(q.WindowEnd)) {
		return Invalid("window times must be HH:MM")
	}
	return s.save("queue", q)
}

// Invalid is an error whose text is safe to show.
type Invalid string

func (i Invalid) Error() string { return string(i) }

// Notifications returns the decrypted destinations.
func (s *Store) Notifications() (notify.Options, error) {
	o := notify.Options{Events: []string{notify.KindSuccess, notify.KindSkip, notify.KindFailed}}
	raw, err := database.Setting(s.db, "notifications")
	if err != nil || raw == "" {
		return o, err
	}
	sealed, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(sealed) < s.box.NonceSize() {
		return o, errors.New("stored notification settings are damaged")
	}
	plain, err := s.box.Open(nil, sealed[:s.box.NonceSize()], sealed[s.box.NonceSize():], nil)
	if err != nil {
		return o, errors.New("cannot decrypt notification settings; was secret.key replaced?")
	}
	return o, json.Unmarshal(plain, &o)
}

// NotificationUpdate leaves a secret alone when its field is nil.
type NotificationUpdate struct {
	Events      []string `json:"events"`
	GotifyURL   string   `json:"gotifyUrl"`
	WebhookURL  *string  `json:"webhookUrl"`
	DiscordURL  *string  `json:"discordUrl"`
	NtfyURL     *string  `json:"ntfyUrl"`
	NtfyToken   *string  `json:"ntfyToken"`
	GotifyToken *string  `json:"gotifyToken"`
}

func host(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (s *Store) SaveNotifications(u NotificationUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.Notifications()
	if err != nil {
		old = notify.Options{}
	}
	next := old
	next.Events = u.Events
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	// A saved token is only ever sent to the server it was saved for.
	if u.GotifyURL == "" || host(u.GotifyURL) != host(old.GotifyURL) {
		next.GotifyToken = ""
	}
	next.GotifyURL = u.GotifyURL
	set(&next.WebhookURL, u.WebhookURL)
	set(&next.DiscordURL, u.DiscordURL)
	set(&next.NtfyURL, u.NtfyURL)
	if next.NtfyURL == "" || host(next.NtfyURL) != host(old.NtfyURL) {
		next.NtfyToken = ""
	}
	set(&next.NtfyToken, u.NtfyToken)
	set(&next.GotifyToken, u.GotifyToken)
	for _, raw := range []string{next.WebhookURL, next.DiscordURL, next.NtfyURL, next.GotifyURL} {
		if raw == "" {
			continue
		}
		if p, err := url.Parse(raw); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			return Invalid("notification addresses must start with http:// or https://")
		}
	}
	plain, err := json.Marshal(next)
	if err != nil {
		return err
	}
	nonce := make([]byte, s.box.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	return database.SetSetting(s.db, "notifications", base64.StdEncoding.EncodeToString(s.box.Seal(nonce, nonce, plain, nil)))
}
