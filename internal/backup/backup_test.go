package backup

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"riftbound/internal/store"
)

func TestBackupProducesReadableCopy(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO card_set (code, name) VALUES ('OGN','Origins')`); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "backups")
	var path string
	for i := 0; i < 2; i++ { // twice the same day: replayable
		if path, err = Run(context.Background(), db, out, "2026-12-05"); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if want := filepath.Join(out, "riftbound-2026-12-05.db"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 {
		t.Errorf("%d files in the backup dir, want 1", len(entries))
	}
	cp, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	var name string
	if err := cp.QueryRow(`SELECT name FROM card_set WHERE code='OGN'`).Scan(&name); err != nil || name != "Origins" {
		t.Errorf("copy holds %q (err %v), want Origins", name, err)
	}
}

func touch(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func TestPruneRetention(t *testing.T) {
	dir := t.TempDir()
	today := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC) // a Sunday
	for i := 0; i < 40; i++ {
		touch(t, dir, "riftbound-"+today.AddDate(0, 0, -i).Format("2006-01-02")+".db")
	}
	touch(t, dir, "notes.txt")
	touch(t, dir, "riftbound-pas-une-date.db")

	removed, err := Prune(dir, today)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"notes.txt",
		"riftbound-2026-11-15.db", "riftbound-2026-11-22.db", "riftbound-2026-11-29.db",
		"riftbound-2026-11-30.db", "riftbound-2026-12-01.db", "riftbound-2026-12-02.db", "riftbound-2026-12-03.db",
		"riftbound-2026-12-04.db", "riftbound-2026-12-05.db", "riftbound-2026-12-06.db",
		"riftbound-pas-une-date.db",
	}
	got := names(t, dir)
	if len(got) != len(want) {
		t.Fatalf("kept %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kept %v\nwant %v", got, want)
		}
	}
	if len(removed) != 30 {
		t.Errorf("removed %d files, want 30", len(removed))
	}
}

func TestMirrorCopiesAndPrunes(t *testing.T) {
	src, mirror := t.TempDir(), filepath.Join(t.TempDir(), "usb")
	file := filepath.Join(src, "riftbound-2026-12-06.db")
	if err := os.WriteFile(file, []byte("backup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mirror, 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, mirror, "riftbound-2026-10-01.db") // a Thursday, long past retention
	if err := Mirror(file, mirror, time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	got := names(t, mirror)
	if len(got) != 1 || got[0] != "riftbound-2026-12-06.db" {
		t.Fatalf("mirror holds %v", got)
	}
	b, _ := os.ReadFile(filepath.Join(mirror, got[0]))
	if string(b) != "backup" {
		t.Errorf("mirror content = %q", b)
	}
}

func TestMirrorFailsWhenDirectoryMissing(t *testing.T) {
	src := t.TempDir()
	file := filepath.Join(src, "riftbound-2026-12-06.db")
	os.WriteFile(file, []byte("backup"), 0o644)
	missing := filepath.Join(t.TempDir(), "usb-not-mounted")
	if err := Mirror(file, missing, time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("want an error: a mirror that is not there must not be created silently")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("the mirror directory must not be created")
	}
}
