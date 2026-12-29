package settings

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What an API key may be used for.
const (
	RoleClient = "client" // queue files and follow them
	RoleWorker = "worker" // convert files for this server
)

// Key is an API key. Only a hash of the secret is stored.
type Key struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Hash     string `json:"hash,omitempty"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"lastUsed"`
}

const maxKeys = 50

func hashKey(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (s *Store) keys() ([]Key, error) {
	list := []Key{}
	return list, s.load("apikeys", &list)
}

// Keys lists them without their hashes.
func (s *Store) Keys() ([]Key, error) {
	list, err := s.keys()
	for i := range list {
		list[i].Hash = ""
	}
	return list, err
}

// CreateKey returns the secret, which cannot be read again afterwards.
func (s *Store) CreateKey(name, role string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", Invalid("give the key a name of up to 60 characters")
	}
	if role != RoleClient && role != RoleWorker {
		return "", Invalid("choose what the key is for")
	}
	buf := make([]byte, 40)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	secret := "rfm_" + base64.RawURLEncoding.EncodeToString(buf[8:])
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.keys()
	if err != nil {
		return "", err
	}
	if len(list) >= maxKeys {
		return "", Invalid("delete a key before making another")
	}
	list = append(list, Key{ID: hex.EncodeToString(buf[:8]), Name: name, Role: role, Hash: hashKey(secret), Created: time.Now().UnixMilli()})
	return secret, s.save("apikeys", list)
}

func (s *Store) DeleteKey(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.keys()
	if err != nil {
		return err
	}
	return s.save("apikeys", slices.DeleteFunc(list, func(k Key) bool { return k.ID == id }))
}

// CheckKey finds the key with this secret and notes that it was used.
func (s *Store) CheckKey(secret string) (Key, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.keys()
	if err != nil {
		return Key{}, false
	}
	hash := hashKey(secret)
	i := slices.IndexFunc(list, func(k Key) bool { return k.Hash == hash })
	if i < 0 {
		return Key{}, false
	}
	// Once a minute is often enough to show it is alive, and spares the database.
	if now := time.Now().UnixMilli(); now-list[i].LastUsed > 60_000 {
		list[i].LastUsed = now
		_ = s.save("apikeys", list)
	}
	return list[i], true
}
