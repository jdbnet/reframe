package database

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// Setting returns a stored value, or "" when it has never been set.
func Setting(db *sqlx.DB, name string) (string, error) {
	var value string
	err := db.Get(&value, `SELECT value FROM settings WHERE name = ?`, name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SetSetting stores a value. REPLACE works the same on SQLite and MariaDB.
func SetSetting(db *sqlx.DB, name, value string) error {
	_, err := db.Exec(`REPLACE INTO settings (name, value) VALUES (?, ?)`, name, value)
	return err
}
