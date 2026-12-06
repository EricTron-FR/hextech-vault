// Package backup keeps dated copies of the database.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	keepDays    = 7  // every backup of the last 7 days, today included
	keepSundays = 28 // plus the Sunday backups of the last 28 days
)

var fileName = regexp.MustCompile(`^riftbound-(\d{4}-\d{2}-\d{2})\.db$`)

// Run writes a consistent copy of the database to dir/riftbound-<day>.db,
// replacing a copy already made that day.
func Run(ctx context.Context, db *sql.DB, dir, day string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "riftbound-"+day+".db")
	tmp := path + ".tmp"
	os.Remove(tmp)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("sauvegarde: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return path, nil
}

// Prune deletes the dated backups of dir that fall outside the retention
// window. Files with another name are left alone.
func Prune(dir string, today time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	y, m, d := today.Date()
	ref := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	var removed []string
	for _, e := range entries {
		match := fileName.FindStringSubmatch(e.Name())
		if match == nil || e.IsDir() {
			continue
		}
		day, err := time.Parse("2006-01-02", match[1])
		if err != nil {
			continue
		}
		age := int(ref.Sub(day).Hours() / 24)
		if age < keepDays || (age < keepSundays && day.Weekday() == time.Sunday) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return removed, err
		}
		removed = append(removed, e.Name())
	}
	return removed, nil
}

// Mirror copies a backup file to a second location and applies the same retention there.
func Mirror(src, mirrorDir string, today time.Time) error {
	// Never create the mirror: a missing directory means the second disk is not
	// mounted, and the copy would land on the very card it is meant to survive.
	if st, err := os.Stat(mirrorDir); err != nil || !st.IsDir() {
		return fmt.Errorf("dossier de copie absent: %s", mirrorDir)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	dst := filepath.Join(mirrorDir, filepath.Base(src))
	out, err := os.Create(dst + ".tmp")
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst + ".tmp")
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(dst + ".tmp")
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst + ".tmp")
		return err
	}
	if err := os.Rename(dst+".tmp", dst); err != nil {
		return err
	}
	_, err = Prune(mirrorDir, today)
	return err
}
