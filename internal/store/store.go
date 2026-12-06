// Package store opens the SQLite database and keeps its schema up to date.
package store

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"riftbound/db"

	_ "modernc.org/sqlite"
)

// PRAGMA lines cannot run inside the migration transaction; Open sets them itself.
var pragmaLine = regexp.MustCompile(`(?m)^\s*PRAGMA\s[^;]*;\s*$`)

// Open opens (creating it if needed) the database at path and applies missing migrations.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	// The web server and the 6 a.m. collector write to the same file: take the write lock up front.
	q.Add("_txlock", "immediate")
	conn, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	// One writer at a time keeps the collector simple and avoids SQLITE_BUSY between pooled connections.
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("PRAGMA journal_mode = WAL"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("journal_mode: %w", err)
	}
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func migrate(conn *sql.DB) error {
	var version int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i, script := range db.Migrations() {
		n := i + 1
		if n <= version {
			continue
		}
		tx, err := conn.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(pragmaLine.ReplaceAllString(script, "")); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", n, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", n)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", n, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %d: %w", n, err)
		}
	}
	return nil
}

// Version returns the schema version of the database.
func Version(conn *sql.DB) (int, error) {
	var v int
	err := conn.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}
