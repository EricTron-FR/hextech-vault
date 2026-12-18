package syncer

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"riftbound/internal/advice"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"riftbound/internal/cardmarket"
	"riftbound/internal/images"
	"riftbound/internal/openrift"
	"riftbound/internal/rifthunt"
	"riftbound/internal/store"
)

// world is the three external sources, each of which can be broken on demand.
type world struct {
	openriftBroken, rifthuntDown, cardmarketDown atomic.Bool
	boxReads                                     atomic.Int32
	guideAt                                      atomic.Value // createdAt of the price guide served, when not the fixture's
	cfg                                          Config
	db                                           *sql.DB
	now                                          time.Time
}

func file(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{now: time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC)} // 06:00 in Paris
	serve := func(h http.HandlerFunc) string {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		return srv.URL
	}
	or := serve(func(rw http.ResponseWriter, r *http.Request) {
		if w.openriftBroken.Load() {
			rw.Write([]byte(`{"error":"nouveau format"}`))
			return
		}
		if r.URL.Path == "/api/v1/products" {
			rw.Write([]byte(`{"products":[{"slug":"origins-proving-grounds","name":"Origins: Proving Grounds"}]}`))
			return
		}
		if r.URL.Path == "/api/v1/products/origins-proving-grounds" {
			w.boxReads.Add(1)
			rw.Write([]byte(`{"contents":[{"printingId":"a","quantity":2}],
				"printings":[{"printingId":"a","shortCode":"OGS-001","setId":"s","markers":[],"finish":"normal"}],
				"sets":[{"id":"s","slug":"OGS"}]}`))
			return
		}
		if r.URL.Path == "/api/v1/prices/links" {
			rw.Write(file(t, "../openrift/testdata/links.json"))
			return
		}
		rw.Write(file(t, "../openrift/testdata/catalog.json"))
	})
	rh := serve(func(rw http.ResponseWriter, r *http.Request) {
		if w.rifthuntDown.Load() {
			http.Error(rw, "down", 500)
			return
		}
		rw.Write(file(t, "../rifthunt/testdata/cards.json"))
	})
	cm := serve(func(rw http.ResponseWriter, r *http.Request) {
		if w.cardmarketDown.Load() {
			http.Error(rw, "down", 503)
			return
		}
		name := map[string]string{
			"/priceGuide/price_guide_22.json":          "price_guide.json",
			"/productList/products_singles_22.json":    "singles.json",
			"/productList/products_nonsingles_22.json": "nonsingles.json",
		}[r.URL.Path]
		body := file(t, "../cardmarket/testdata/"+name)
		if at, _ := w.guideAt.Load().(string); at != "" && name == "price_guide.json" {
			body = []byte(strings.Replace(string(body), "2026-12-05T00:53:25+0100", at, 1))
		}
		rw.Write(body)
	})
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "riftbound.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w.db = db
	w.cfg = Config{
		DataDir:    dir,
		OpenRift:   &openrift.Client{BaseURL: or},
		RiftHunt:   &rifthunt.Client{BaseURL: rh},
		Cardmarket: &cardmarket.Client{BaseURL: cm, Game: 22},
		Now:        func() time.Time { return w.now },
		SkipImages: true,
	}
	return w
}

func (w *world) run() Report { return Run(context.Background(), w.db, w.cfg) }

func (w *world) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (w *world) metrics(t *testing.T) string {
	t.Helper()
	return string(file(t, filepath.Join(w.cfg.DataDir, "metrics.prom")))
}

func step(t *testing.T, r Report, name string) StepResult {
	t.Helper()
	for _, s := range r.Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q in %+v", name, r.Steps)
	return StepResult{}
}

func hasLine(text, line string) bool {
	for _, l := range strings.Split(text, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

func TestSyncEndToEnd(t *testing.T) {
	w := newWorld(t)
	r := w.run()
	if r.Failed() {
		t.Fatalf("report failed: %+v", r.Steps)
	}
	if r.Day != "2026-12-05" {
		t.Errorf("Day = %s", r.Day)
	}
	// 21 OpenRift cards (3 of them Chinese only) + ogn-271 and rad-r01, which only RiftHunt lists in sets OpenRift has.
	if n := w.count(t, `SELECT count(*) FROM card WHERE source='openrift'`); n != 21 {
		t.Errorf("%d openrift cards, want 21", n)
	}
	if n := w.count(t, `SELECT count(*) FROM card WHERE source='rifthunt' AND riftbound_id IN ('ogn-271','rad-r01')`); n != 2 {
		t.Errorf("%d rifthunt-only cards, want 2", n)
	}
	if n := w.count(t, `SELECT count(*) FROM card WHERE riftbound_id LIKE 'opp-%'`); n != 0 {
		t.Error("RiftHunt cards of a set OpenRift does not have must be left out")
	}
	if n := w.count(t, `SELECT base_size FROM card_set WHERE code='OGN'`); n != 298 {
		t.Errorf("OGN base_size = %d, want 298", n)
	}
	if n := w.count(t, `SELECT count(*) FROM card WHERE is_base=1 AND riftbound_id IN ('ogn-001','ogn-255','ogn-271','ogn-279')`); n != 4 {
		t.Errorf("%d of the four plain OGN cards are base, want 4", n)
	}
	if n := w.count(t, `SELECT count(*) FROM card WHERE is_base=1 AND riftbound_id IN ('ogn-303','ogn-007a','ogn-255-promo','ogn-001-promo')`); n != 0 {
		t.Errorf("%d variants or promos flagged as base, want 0", n)
	}
	// Scorcher normal+foil, Ahri base, overnumbered, signed (foil only) + 2 sealed.
	// The reading is kept under the minute its file was published.
	if n := w.count(t, `SELECT count(*) FROM price_point WHERE day='2026-12-05T00:53'`); n != 7 {
		t.Errorf("%d price points, want 7", n)
	}
	if _, err := os.Stat(filepath.Join(w.cfg.DataDir, "backups", "riftbound-2026-12-05.db")); err != nil {
		t.Errorf("backup: %v", err)
	}
	m := w.metrics(t)
	for _, line := range []string{
		`riftbound_sync_step_failed{step="prices"} 0`,
		`riftbound_sync_step_failed{step="openrift"} 0`,
		`riftbound_catalogue_cards 23`,
		`riftbound_catalogue_sources_diverged 0`,
		`riftbound_prices_fresh 7`,
		`riftbound_cardmarket_products_unmatched 2`,
		`riftbound_sync_last_success_timestamp_seconds 1796446800`,
		`riftbound_sync_last_run_timestamp_seconds 1796446800`,
	} {
		if !hasLine(m, line) {
			t.Errorf("metrics lack %q\n%s", line, m)
		}
	}
}

func TestSyncDayIsParisDate(t *testing.T) {
	w := newWorld(t)
	w.now = time.Date(2026, 12, 5, 23, 30, 0, 0, time.UTC) // already the 6th in Paris
	if r := w.run(); r.Day != "2026-12-06" {
		t.Errorf("Day = %s, want 2026-12-06", r.Day)
	}
}

func TestSyncIsIdempotent(t *testing.T) {
	w := newWorld(t)
	counts := func() [4]int {
		return [4]int{
			w.count(t, `SELECT count(*) FROM card`), w.count(t, `SELECT count(*) FROM card_finish`),
			w.count(t, `SELECT count(*) FROM cardmarket_product`), w.count(t, `SELECT count(*) FROM price_point`),
		}
	}
	w.run()
	first := counts()
	if r := w.run(); r.Failed() {
		t.Fatalf("second run failed: %+v", r.Steps)
	}
	if second := counts(); first != second {
		t.Errorf("first=%v second=%v", first, second)
	}
}

func TestSyncCardmarketDownStillBacksUp(t *testing.T) {
	w := newWorld(t)
	w.cardmarketDown.Store(true)
	r := w.run()
	if !r.Failed() {
		t.Fatal("report should be failed")
	}
	if step(t, r, "cardmarket").Err == nil {
		t.Error("cardmarket step should carry the error")
	}
	if s := step(t, r, "prices"); !s.Skipped || s.Err != nil {
		t.Errorf("prices step = %+v, want skipped", s)
	}
	if n := w.count(t, `SELECT count(*) FROM price_point`); n != 0 {
		t.Errorf("%d price points written, want 0", n)
	}
	if _, err := os.Stat(filepath.Join(w.cfg.DataDir, "backups", "riftbound-2026-12-05.db")); err != nil {
		t.Errorf("backup must still run: %v", err)
	}
	m := w.metrics(t)
	if !hasLine(m, `riftbound_sync_step_failed{step="cardmarket"} 1`) {
		t.Errorf("metrics:\n%s", m)
	}
	if strings.Contains(m, "riftbound_sync_last_success_timestamp_seconds 1796446800") {
		t.Error("a failed run must not move the last-success timestamp")
	}
}

func TestSyncCatalogueBrokenStillRecordsPrices(t *testing.T) {
	w := newWorld(t)
	if r := w.run(); r.Failed() {
		t.Fatalf("first run failed: %+v", r.Steps)
	}
	cards := w.count(t, `SELECT count(*) FROM card`)

	w.now = w.now.AddDate(0, 0, 1)
	w.openriftBroken.Store(true)
	r := w.run()
	if !r.Failed() || step(t, r, "openrift").Err == nil {
		t.Fatalf("openrift step should fail: %+v", r.Steps)
	}
	if !step(t, r, "rifthunt").Skipped || !step(t, r, "catalogue").Skipped {
		t.Errorf("rifthunt and catalogue should be skipped: %+v", r.Steps)
	}
	if n := w.count(t, `SELECT count(*) FROM card`); n != cards {
		t.Errorf("%d cards, want %d unchanged", n, cards)
	}
	// The same file read a day later is the same reading: nothing is added.
	if n := w.count(t, `SELECT count(*) FROM price_point WHERE day='2026-12-05T00:53' AND carried=0`); n != 7 || w.count(t, `SELECT count(*) FROM price_point`) != 7 {
		t.Errorf("%d fresh price points for the file, want 7 and no other", n)
	}
	if s := step(t, r, "prices"); s.Err != nil || s.Skipped {
		t.Errorf("prices step = %+v", s)
	}
	// The earlier success stays visible to the "no reading for 36 h" alert.
	if m := w.metrics(t); !hasLine(m, "riftbound_sync_last_success_timestamp_seconds 1796446800") {
		t.Errorf("last success should stay at the first run:\n%s", m)
	}
}

func TestSyncSecondSourceDownStillImports(t *testing.T) {
	w := newWorld(t)
	w.rifthuntDown.Store(true)
	r := w.run()
	if !r.Failed() || step(t, r, "rifthunt").Err == nil {
		t.Fatalf("rifthunt step should fail: %+v", r.Steps)
	}
	if n := w.count(t, `SELECT count(*) FROM card`); n != 21 {
		t.Errorf("%d cards, want the 21 of the main source", n)
	}
	if n := w.count(t, `SELECT count(*) FROM price_point`); n != 7 {
		t.Errorf("%d price points, want 7", n)
	}
}

func TestSyncMirrorsBackup(t *testing.T) {
	w := newWorld(t)
	w.cfg.MirrorDir = filepath.Join(t.TempDir(), "usb")
	if err := os.Mkdir(w.cfg.MirrorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := w.run(); r.Failed() {
		t.Fatalf("%+v", r.Steps)
	}
	if _, err := os.Stat(filepath.Join(w.cfg.MirrorDir, "riftbound-2026-12-05.db")); err != nil {
		t.Errorf("mirror: %v", err)
	}
}

// toServer sends every request to one test server, whatever host it names.
type toServer struct{ base string }

func (rt toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	u := rt.base + r.URL.Path
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, u, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultTransport.RoundTrip(req)
}

func TestSyncDownloadsImages(t *testing.T) {
	w := newWorld(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		rw.Write([]byte("img"))
	}))
	t.Cleanup(srv.Close)
	w.cfg.SkipImages = false
	w.cfg.Images = &images.Downloader{HTTP: &http.Client{Transport: toServer{srv.URL}}, Variants: images.Variants}

	r := w.run()
	if r.Failed() {
		t.Fatalf("%+v", r.Steps)
	}
	// Every card whose number RiftHunt knows gets an image; promo and metal printings borrow it.
	// The five cards RiftHunt has no picture for (ogn-279, both ogs-017 metals, both unl-t02) take OpenRift's.
	if n := w.count(t, `SELECT count(*) FROM card WHERE image_path IS NULL`); n != 0 {
		t.Errorf("%d cards without an image, want none", n)
	}
	for _, p := range []string{"images/ogn-303s.webp", "images/thumb/ogn-303s.webp", "images/ogn-255-promo-metal.webp", "images/ogn-271.webp"} {
		if _, err := os.Stat(filepath.Join(w.cfg.DataDir, p)); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	before := hits.Load()
	if r := w.run(); r.Failed() || hits.Load() != before {
		t.Errorf("second run: failed=%v, %d new image requests, want 0", r.Failed(), hits.Load()-before)
	}
}

func TestRunFillsTheBoxesWhoseCardsAreKnownOnce(t *testing.T) {
	w := newWorld(t)
	if r := w.run(); r.Failed() {
		t.Fatalf("run: %+v", r.Steps)
	}
	const inside = `SELECT COALESCE(SUM(pc.qty),0) FROM product_card pc JOIN product p ON p.id = pc.product_id WHERE p.name = 'Proving Grounds'`
	if n := w.count(t, inside); n != 2 {
		t.Fatalf("cards in Proving Grounds = %d", n)
	}
	w.run()
	if n := w.count(t, inside); n != 2 || w.boxReads.Load() != 1 {
		t.Errorf("second run: %d cards, product read %d times", n, w.boxReads.Load())
	}
}

func TestEachNewPriceFileIsAReadingAndTheSameFileNone(t *testing.T) {
	w := newWorld(t)
	points := func(key string) int { return w.count(t, `SELECT count(*) FROM price_point WHERE day = ?`, key) }
	w.run() // the file of 00:53 on the 5th
	w.run() // read again: nothing more
	if points("2026-12-05T00:53") != 7 || w.count(t, `SELECT count(*) FROM price_point`) != 7 {
		t.Fatalf("one file read twice: %d points, %d in all", points("2026-12-05T00:53"), w.count(t, `SELECT count(*) FROM price_point`))
	}
	// Cardmarket publishes again the same evening; a reading the same day keeps both.
	w.guideAt.Store("2026-12-05T21:14:50+0100")
	w.now = time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC) // 23:00 in Paris, still the 5th
	r := w.run()
	if r.Failed() {
		t.Fatalf("%+v", r.Steps)
	}
	if points("2026-12-05T00:53") != 7 || points("2026-12-05T21:14") != 7 {
		t.Errorf("points: %d for the night file, %d for the evening one, want 7 and 7", points("2026-12-05T00:53"), points("2026-12-05T21:14"))
	}
	if d := step(t, r, "prices").Detail; !strings.Contains(d, "2026-12-05 21:14") {
		t.Errorf("the report should name the file read: %q", d)
	}
	// A file published the day before the reading: the value of both days is told again.
	w.guideAt.Store("2026-12-06T23:10:00+0100")
	w.now = time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)
	w.run()
	if n := w.count(t, `SELECT count(*) FROM portfolio_snapshot WHERE scope = 'all' AND day IN ('2026-12-06', '2026-12-07')`); n != 2 {
		t.Errorf("%d daily values, want the 6th and the 7th", n)
	}
}

func TestSyncRunsAdvice(t *testing.T) {
	w := newWorld(t)
	if r := w.run(); r.Failed() {
		t.Fatalf("%+v", r.Steps)
	}
	// A card bought for resale, its set leaving Standard within a month: to sell.
	w.db.Exec(`UPDATE card_set SET rotates_on = '2027-01-01'`)
	res, err := w.db.Exec(`INSERT INTO movement (card_finish_id, moved_on, qty, origin)
		SELECT item_id, '2026-12-01', 1, 'achat' FROM price_point WHERE item_kind = 'card' LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	w.db.Exec(`INSERT INTO purchase (kind, ref_id, paid_cents, for_resale) VALUES ('movement', ?, 100, 1)`, id)
	step := func(r Report) StepResult {
		for _, s := range r.Steps {
			if s.Name == "advice" {
				return s
			}
		}
		t.Fatalf("no advice step: %+v", r.Steps)
		return StepResult{}
	}
	first := step(w.run())
	if first.Err != nil || first.Detail != "0 conseils d'achat, 1 à vendre dont 1 nouveau" {
		t.Errorf("first run: %+v", first)
	}
	second := step(w.run())
	if second.Err != nil || second.Detail != "0 conseils d'achat, 1 à vendre dont 0 nouveau" {
		t.Errorf("second run the same day tells again: %+v", second)
	}
}

func TestSellBodyNamesThreeCards(t *testing.T) {
	list := []advice.Advice{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}, {Name: "E"}}
	if got := sellBody(list); got != "A, B, C, et 2 autres" {
		t.Errorf("sellBody = %q", got)
	}
	if got := sellBody(list[:2]); got != "A, B" {
		t.Errorf("sellBody = %q", got)
	}
}
