// Package auth signs in the single local admin and keeps sessions in the database, so they
// survive restarts. To add SSO, verify the identity and then call Start.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"github.com/jdbnet/reframe/internal/database"
)

const (
	CookieName = "reframe_session"
	lifetime   = 30 * 24 * time.Hour
	// Changing the username or password signs everyone out; this setting is how we notice.
	credentialSetting = "admin_credential"
)

type Auth struct {
	db       *sqlx.DB
	username string
	password string
	disabled bool
}

func New(db *sqlx.DB, username, password string, disabled bool) (*Auth, error) {
	a := &Auth{db: db, username: username, password: password, disabled: disabled}
	if disabled {
		return a, nil
	}
	// bcrypt takes at most 72 bytes, so hash down to a fixed length first.
	sum := sha256.Sum256([]byte(username + "\x00" + password))
	stored, err := database.Setting(db, credentialSetting)
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(stored), sum[:]) == nil {
		return a, nil
	}
	hash, err := bcrypt.GenerateFromPassword(sum[:], bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`DELETE FROM sessions`); err != nil {
		return nil, err
	}
	return a, database.SetSetting(db, credentialSetting, string(hash))
}

// Required reports whether a login is needed at all.
func (a *Auth) Required() bool { return !a.disabled }

// Check reports whether the credentials are the admin's.
func (a *Auth) Check(username, password string) bool {
	equal := func(x, y string) int {
		hx, hy := sha256.Sum256([]byte(x)), sha256.Sum256([]byte(y))
		return subtle.ConstantTimeCompare(hx[:], hy[:])
	}
	return !a.disabled && equal(username, a.username)&equal(password, a.password) == 1
}

// Start creates a session and sets its cookie.
func (a *Auth) Start(w http.ResponseWriter, r *http.Request, username string) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	now := time.Now()
	if _, err := a.db.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT INTO sessions (token_hash, username, expires_at) VALUES (?, ?, ?)`,
		hashToken(token), username, now.Add(lifetime).Unix()); err != nil {
		return err
	}
	http.SetCookie(w, cookie(r, token, int(lifetime.Seconds())))
	return nil
}

// End deletes the current session and clears the cookie.
func (a *Auth) End(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, cookie(r, "", -1))
	c, err := r.Cookie(CookieName)
	if err != nil {
		return nil
	}
	_, err = a.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, hashToken(c.Value))
	return err
}

// User returns who is signed in. With auth disabled everyone is the admin.
func (a *Auth) User(r *http.Request) (string, bool) {
	if a.disabled {
		return a.username, true
	}
	c, err := r.Cookie(CookieName)
	if err != nil {
		return "", false
	}
	var username string
	err = a.db.Get(&username, `SELECT username FROM sessions WHERE token_hash = ? AND expires_at > ?`,
		hashToken(c.Value), time.Now().Unix())
	return username, err == nil
}

func cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

// Only the hash is stored, so a copy of the database cannot be used to sign in.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
