// Package database opens SQLite or MariaDB and applies the embedded migrations.
package database

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"

	"github.com/jdbnet/reframe/internal/config"
)

// Each driver has its own directory; the two must hold the same file names.
//
//go:embed migrations
var migrations embed.FS

// Open connects to the configured database and brings its schema up to date.
func Open(c config.Config) (*sqlx.DB, error) {
	var (
		db  *sqlx.DB
		err error
	)
	switch c.DBDriver {
	case config.MariaDB:
		db, err = sqlx.Connect("mysql", mariaDSN(c))
	default:
		db, err = openSQLite(c.DataDir)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", c.DBDriver, err)
	}
	if err := migrate(db, c.DBDriver); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func openSQLite(dir string) (*sqlx.DB, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_txlock", "immediate")
	return sqlx.Connect("sqlite", "file:"+filepath.Join(dir, "reframe.db")+"?"+q.Encode())
}

func mariaDSN(c config.Config) string {
	m := mysql.NewConfig()
	m.User, m.Passwd, m.DBName = c.DBUser, c.DBPassword, c.DBName
	m.Net, m.Addr = "tcp", net.JoinHostPort(c.DBHost, strconv.Itoa(c.DBPort))
	m.ParseTime = true
	// Lets a migration file hold several statements.
	m.MultiStatements = true
	return m.FormatDSN()
}

// migrate runs, in name order, every file that has not been applied yet. MariaDB commits DDL
// immediately, so keep each file small: a half-applied one has to be tidied up by hand there.
func migrate(db *sqlx.DB, driver string) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name VARCHAR(255) PRIMARY KEY)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	dir := path.Join("migrations", driver)
	entries, err := fs.ReadDir(migrations, dir)
	if err != nil {
		return err
	}
	for _, e := range entries { // ReadDir sorts by name
		var done int
		if err := db.Get(&done, `SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, e.Name()); err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		script, err := migrations.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(script)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, e.Name()); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
