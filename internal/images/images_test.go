package images

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"testing"

	"riftbound/internal/catalogue"
	"riftbound/internal/store"
)

func setup(t *testing.T, keys ...string) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "riftbound.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var cards []catalogue.Card
	for _, k := range keys {
		cards = append(cards, catalogue.Card{Key: k, SetCode: "OGN", Number: k[4:], Name: k, Finishes: []string{"foil"}, Source: "openrift"})
	}
	if _, err := catalogue.Import(context.Background(), db, nil, cards, "2026-12-05"); err != nil {
		t.Fatal(err)
	}
	return db, dir
}

func imageServer(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		if r.URL.Path == "/cards/missing.webp" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("width") == "256" || r.URL.Query().Get("w") == "256" {
			w.Write([]byte("thumb:" + r.URL.Path))
			return
		}
		w.Write([]byte("full:" + r.URL.Path))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func imagePath(t *testing.T, db *sql.DB, key string) string {
	t.Helper()
	var p sql.NullString
	if err := db.QueryRow(`SELECT image_path FROM card WHERE riftbound_id = ?`, key).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p.String
}

func tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func TestDownloadWritesFileAndPath(t *testing.T) {
	db, dir := setup(t, "ogn-303*")
	var hits int32
	srv := imageServer(t, &hits)
	d := &Downloader{HTTP: srv.Client(), Variants: withThumb}
	ok, failed, err := d.Download(context.Background(), db, dir, map[string]string{"ogn-303*": srv.URL + "/cards/OGN-303s.webp"})
	if err != nil || ok != 1 || failed != 0 {
		t.Fatalf("ok=%d failed=%d err=%v", ok, failed, err)
	}
	if got := imagePath(t, db, "ogn-303*"); got != "images/ogn-303s.webp" {
		t.Errorf("image_path = %q", got)
	}
	full, _ := os.ReadFile(filepath.Join(dir, "images", "ogn-303s.webp"))
	thumb, _ := os.ReadFile(filepath.Join(dir, "images", "thumb", "ogn-303s.webp"))
	if string(full) != "full:/cards/OGN-303s.webp" || string(thumb) != "thumb:/cards/OGN-303s.webp" {
		t.Errorf("full=%q thumb=%q", full, thumb)
	}
}

func TestDownloadSkipsExisting(t *testing.T) {
	db, dir := setup(t, "ogn-001")
	var hits int32
	srv := imageServer(t, &hits)
	d := &Downloader{HTTP: srv.Client(), Variants: withThumb}
	urls := map[string]string{"ogn-001": srv.URL + "/cards/OGN-001.webp"}
	if _, _, err := d.Download(context.Background(), db, dir, urls); err != nil {
		t.Fatal(err)
	}
	before := atomic.LoadInt32(&hits)
	ok, failed, err := d.Download(context.Background(), db, dir, urls)
	if err != nil || ok != 0 || failed != 0 {
		t.Fatalf("second call: ok=%d failed=%d err=%v", ok, failed, err)
	}
	if after := atomic.LoadInt32(&hits); after != before {
		t.Errorf("second call made %d requests, want 0", after-before)
	}
	// A recorded path whose file is gone is downloaded again.
	os.Remove(filepath.Join(dir, "images", "ogn-001.webp"))
	if ok, _, _ := d.Download(context.Background(), db, dir, urls); ok != 1 {
		t.Errorf("missing file: ok=%d, want 1", ok)
	}
}

func TestDownloadCountsFailures(t *testing.T) {
	db, dir := setup(t, "ogn-001", "ogn-002", "ogn-003")
	var hits int32
	srv := imageServer(t, &hits)
	d := &Downloader{HTTP: srv.Client(), Variants: fullOnly}
	ok, failed, err := d.Download(context.Background(), db, dir, map[string]string{
		"ogn-001": srv.URL + "/cards/OGN-001.webp",
		"ogn-002": srv.URL + "/cards/missing.webp",
		"ogn-003": srv.URL + "/cards/OGN-003.png?accountingTag=RB",
	})
	if err != nil || ok != 2 || failed != 1 {
		t.Fatalf("ok=%d failed=%d err=%v", ok, failed, err)
	}
	got := tree(t, filepath.Join(dir, "images"))
	if len(got) != 2 || got[0] != "ogn-001.webp" || got[1] != "ogn-003.png" {
		t.Errorf("files = %v, want the two successes and no partial file", got)
	}
	if p := imagePath(t, db, "ogn-002"); p != "" {
		t.Errorf("failed card has image_path %q", p)
	}
}

func withThumb(u string) (full, thumb, ext string) { return u, u + "?width=256", "" }
func fullOnly(u string) (full, thumb, ext string)  { return u, "", "" }

func TestVariantsAskRiotCDNForWebP(t *testing.T) {
	full, thumb, ext := Variants("https://cmsassets.rgpub.io/sanity/images/x/y/abc-744x1039.png?accountingTag=RB")
	if full != "https://cmsassets.rgpub.io/sanity/images/x/y/abc-744x1039.png?accountingTag=RB&fm=webp" ||
		thumb != "https://cmsassets.rgpub.io/sanity/images/x/y/abc-744x1039.png?accountingTag=RB&fm=webp&w=256" || ext != ".webp" {
		t.Errorf("full=%q thumb=%q ext=%q", full, thumb, ext)
	}
	if full, _, _ := Variants("https://cmsassets.rgpub.io/sanity/images/x/y/abc.png"); full != "https://cmsassets.rgpub.io/sanity/images/x/y/abc.png?fm=webp" {
		t.Errorf("no query string: full=%q", full)
	}
	for _, u := range []string{"https://example.test/cards/a.png?x=1", "::bad url"} {
		if full, thumb, ext := Variants(u); full != u || thumb != "" || ext != "" {
			t.Errorf("%q: full=%q thumb=%q ext=%q, want the address untouched and no thumbnail", u, full, thumb, ext)
		}
	}
}

func TestDownloadUsesVariantExtension(t *testing.T) {
	db, dir := setup(t, "ogn-001")
	var hits int32
	srv := imageServer(t, &hits)
	d := &Downloader{HTTP: srv.Client(), Variants: func(u string) (string, string, string) { return u + "?fm=webp", u + "?fm=webp&w=256", ".webp" }}
	if ok, _, err := d.Download(context.Background(), db, dir, map[string]string{"ogn-001": srv.URL + "/cards/abc.png"}); err != nil || ok != 1 {
		t.Fatalf("ok=%d err=%v", ok, err)
	}
	if got := imagePath(t, db, "ogn-001"); got != "images/ogn-001.webp" {
		t.Errorf("image_path = %q, want the extension of what was actually downloaded", got)
	}
}

func TestVariantsOpenRiftThumbnail(t *testing.T) {
	full, thumb, ext := Variants("https://openrift.app/media/cards/abc-full.webp")
	if full != "https://openrift.app/media/cards/abc-full.webp" || thumb != "https://openrift.app/media/cards/abc-240w.webp" || ext != ".webp" {
		t.Errorf("full=%q thumb=%q ext=%q", full, thumb, ext)
	}
}
