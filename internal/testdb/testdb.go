// Package testdb opens throwaway databases for tests.
package testdb

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/jdbnet/reframe/internal/config"
	"github.com/jdbnet/reframe/internal/database"
)

// Drivers lists the databases to test against. MariaDB joins in when TEST_DB_HOST is set.
func Drivers() []string {
	if os.Getenv("TEST_DB_HOST") == "" {
		return []string{config.SQLite}
	}
	return []string{config.SQLite, config.MariaDB}
}

// Open returns a migrated, empty database that is removed when the test ends.
// For MariaDB, TEST_DB_USER needs permission to create and drop databases.
func Open(t testing.TB, driver string) *sqlx.DB {
	t.Helper()
	c := config.Config{DBDriver: driver, DataDir: t.TempDir()}
	if driver == config.MariaDB {
		MariaDB(t, &c)
	}
	db, err := database.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// MariaDB points c at a new database that is dropped when the test ends.
func MariaDB(t testing.TB, c *config.Config) {
	t.Helper()
	c.DBDriver = config.MariaDB
	c.DBHost = os.Getenv("TEST_DB_HOST")
	c.DBPort = 3306
	if p, err := strconv.Atoi(os.Getenv("TEST_DB_PORT")); err == nil {
		c.DBPort = p
	}
	c.DBUser = os.Getenv("TEST_DB_USER")
	c.DBPassword = os.Getenv("TEST_DB_PASSWORD")
	c.DBName = fmt.Sprintf("test_%d", time.Now().UnixNano())

	m := mysql.NewConfig()
	m.User, m.Passwd = c.DBUser, c.DBPassword
	m.Net, m.Addr = "tcp", fmt.Sprintf("%s:%d", c.DBHost, c.DBPort)
	admin, err := sqlx.Connect("mysql", m.FormatDSN())
	if err != nil {
		t.Fatalf("connect to mariadb: %v", err)
	}
	if _, err := admin.Exec("CREATE DATABASE " + c.DBName); err != nil {
		t.Fatalf("create %s: %v", c.DBName, err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP DATABASE " + c.DBName)
		_ = admin.Close()
	})
}
