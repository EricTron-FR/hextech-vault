package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"riftbound/internal/catalogue"
	"riftbound/internal/scan"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"riftbound/internal/testdb"
)

type client struct {
	t   *testing.T
	url string
}

func start(t *testing.T) (*client, *Server) {
	t.Helper()
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 100, 80)
	testdb.Price(t, db, "tst-009", "foil", testdb.Day1, 1000, 900)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "images", "thumb"), 0o755)
	os.WriteFile(filepath.Join(dir, "images", "tst-001.webp"), []byte("img"), 0o644)
	os.WriteFile(filepath.Join(dir, "riftbound.db"), []byte("DB"), 0o644)
	s := &Server{DB: db, DataDir: dir, Scan: &scan.Index{},
		Static: fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}, "assets/a.js": {Data: []byte("js")}},
		Now:    func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &client{t, srv.URL}, s
}

func (c *client) do(method, path string, body any, into any) int {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if into != nil {
		if err := json.Unmarshal(raw, into); err != nil {
			c.t.Fatalf("%s %s: %v in %s", method, path, err, raw)
		}
	}
	return resp.StatusCode
}

type M = map[string]any

func TestEntryShowsUpEverywhere(t *testing.T) {
	c, _ := start(t)
	var mv M
	if code := c.do("POST", "/api/quick", M{"text": "tst 1 x2", "lang": "FR"}, &mv); code != 200 || mv["key"] != "tst-001" {
		t.Fatalf("quick: %d %v", code, mv)
	}
	var cat struct {
		PriceDay string
		Cards    []cardJSON
	}
	c.do("GET", "/api/catalog", nil, &cat)
	if len(cat.Cards) != 15 || cat.PriceDay != testdb.Day1 {
		t.Fatalf("%d cards, price day %q", len(cat.Cards), cat.PriceDay)
	}
	first := cat.Cards[0]
	if first.Key != "tst-001" || !first.Base || first.BaseFinish != "normal" || len(first.Finishes) != 2 || first.Finishes[0].Finish != "normal" ||
		first.Finishes[0].Own["FR"] != 2 || *first.Finishes[0].Price != 100 || first.Finishes[1].Price != nil {
		t.Errorf("tst-001 = %+v", first)
	}
	var sets []setJSON
	c.do("GET", "/api/sets", nil, &sets)
	if len(sets) != 2 || sets[0].Code != "TST" || sets[0].BaseOwned != 1 || *sets[0].BaseSize != 12 || sets[0].OwnedCents != 200 ||
		sets[0].FullsetCents != 1100 || sets[0].RemainingCents != 900 || sets[0].ExtraTotal != 1 || len(sets[0].Index) != 1 {
		t.Errorf("sets = %+v", sets[0])
	}
	if sets[1].Code != "PRM" || sets[1].BaseSize != nil || sets[1].Total != 2 {
		t.Errorf("annex set = %+v", sets[1])
	}
	var sum M
	c.do("GET", "/api/market/summary", nil, &sum)
	if sum["totalCents"] != 200.0 || sum["nonEnglishCents"] != 200.0 {
		t.Errorf("summary = %v", sum)
	}
	var hist []M
	c.do("GET", "/api/market/history?scope=TST", nil, &hist)
	if len(hist) != 1 || hist[0]["owned"] != 200.0 {
		t.Errorf("history = %v", hist)
	}
	var detail struct {
		Movements []M
		History   []M
	}
	c.do("GET", "/api/cards/TST-001", nil, &detail)
	if len(detail.Movements) != 1 || len(detail.History) != 1 {
		t.Errorf("card detail = %+v", detail)
	}
}

func TestErrorsAreReadable(t *testing.T) {
	c, _ := start(t)
	var e M
	if code := c.do("POST", "/api/quick", M{"text": "xyz 1"}, &e); code != 400 || !strings.Contains(e["error"].(string), "XYZ") {
		t.Errorf("unknown set: %d %v", code, e)
	}
	if code := c.do("POST", "/api/movements", M{"key": "tst-001", "qty": -1}, &e); code != 409 {
		t.Errorf("removing a card not owned: %d %v", code, e)
	}
	if code := c.do("POST", "/api/movements/77/undo", nil, &e); code != 404 {
		t.Errorf("undo of nothing: %d", code)
	}
	if code := c.do("GET", "/api/cards/nope-1", nil, &e); code != 404 {
		t.Errorf("unknown card: %d", code)
	}
	if code := c.do("GET", "/api/nope", nil, &e); code != 404 || e["error"] == nil {
		t.Errorf("unknown route must answer JSON, not the app: %d %v", code, e)
	}
	req, _ := http.NewRequest("POST", c.url+"/api/movements", strings.NewReader("{not json"))
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != 400 {
		t.Errorf("bad JSON: %d", resp.StatusCode)
	}
}

func TestFillSetAndUndoOverHTTP(t *testing.T) {
	c, _ := start(t)
	var out M
	if code := c.do("POST", "/api/sets/TST/fill", M{"lang": "FR"}, &out); code != 200 || out["added"] != 12.0 {
		t.Fatalf("fill: %d %v", code, out)
	}
	c.do("POST", "/api/sets/TST/fill", M{"lang": "FR"}, &out)
	if out["added"] != 0.0 {
		t.Errorf("second fill added %v", out["added"])
	}
	var moves []M
	c.do("GET", "/api/movements?limit=1", nil, &moves)
	var rev []M
	id := int(moves[0]["id"].(float64))
	if code := c.do("POST", "/api/movements/"+itoa(id)+"/undo", nil, &rev); code != 200 || len(rev) != 12 {
		t.Fatalf("undo: %d, %d lines", code, len(rev))
	}
	if code := c.do("POST", "/api/movements/"+itoa(id)+"/undo", nil, nil); code != 409 {
		t.Errorf("second undo: %d", code)
	}
	if code := c.do("PATCH", "/api/sets/prm", M{"hidden": true}, nil); code != 200 {
		t.Errorf("hide: %d", code)
	}
	var sets []setJSON
	c.do("GET", "/api/sets", nil, &sets)
	if !sets[1].Hidden || sets[0].BaseOwned != 0 {
		t.Errorf("sets = %+v", sets)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestWishUnderItsPriceIsANotice(t *testing.T) {
	c, _ := start(t) // tst-001 is quoted 1,00 €, offered from 0,80 €
	var wishes []wishJSON
	c.do("PUT", "/api/wishes/tst-001", M{"qty": 1, "maxCents": 50}, nil)
	c.do("GET", "/api/wishes", nil, &wishes)
	if len(wishes) != 1 || wishes[0].AlertCents != nil {
		t.Fatalf("above the price asked, nothing to tell: %+v", wishes)
	}
	// Asking for a price the card already has is told at once, without waiting for the morning.
	c.do("PUT", "/api/wishes/tst-001", M{"qty": 1, "maxCents": 150}, nil)
	c.do("GET", "/api/wishes", nil, &wishes)
	if w := wishes[0]; w.AlertCents == nil || *w.AlertCents != 80 || w.AlertSeen || w.AlertOn != "2026-12-05" {
		t.Fatalf("notice = %+v", w)
	}
	if code := c.do("POST", "/api/wishes/seen", M{}, nil); code != 200 {
		t.Fatalf("seen: %d", code)
	}
	c.do("GET", "/api/wishes", nil, &wishes)
	if w := wishes[0]; w.AlertCents == nil || !w.AlertSeen {
		t.Errorf("after reading: %+v", w)
	}
}

func TestWishesDecksAndOffCatalogue(t *testing.T) {
	c, _ := start(t)
	if code := c.do("PUT", "/api/wishes/tst-007a", M{"qty": 2, "reason": "deck"}, nil); code != 200 {
		t.Fatalf("wish: %d", code)
	}
	if code := c.do("PUT", "/api/wishes/nope", M{"qty": 1}, nil); code != 404 {
		t.Errorf("wish for an unknown card: %d", code)
	}
	var wishes []wishJSON
	c.do("GET", "/api/wishes", nil, &wishes)
	if code := c.do("PUT", "/api/wishes/tst-007a", M{"qty": 2, "reason": "deck", "maxCents": 450}, nil); code != 200 {
		t.Fatalf("threshold: %d", code)
	}
	c.do("GET", "/api/wishes", nil, &wishes)
	if len(wishes) != 1 || wishes[0].MaxCents == nil || *wishes[0].MaxCents != 450 {
		t.Errorf("threshold not kept: %+v", wishes)
	}
	if len(wishes) != 1 || wishes[0].Qty != 2 {
		t.Errorf("wishes = %+v", wishes)
	}
	c.do("DELETE", "/api/wishes/tst-007a", nil, nil)
	c.do("GET", "/api/wishes", nil, &wishes)
	if len(wishes) != 0 {
		t.Error("wish not deleted")
	}

	var made M
	c.do("POST", "/api/decks", M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "main", "qty": 3}}}, &made)
	id := itoa(int(made["id"].(float64)))
	if code := c.do("PUT", "/api/decks/"+id, M{"name": "Fury 2", "cards": []M{{"key": "nope", "qty": 1}}}, nil); code != 400 {
		t.Errorf("deck with an unknown card: %d", code)
	}
	var decks []deckJSON
	c.do("GET", "/api/decks", nil, &decks)
	if len(decks) != 1 || decks[0].Name != "Fury" || decks[0].Legend != "tst-009" || len(decks[0].Cards) != 1 || decks[0].Cards[0].Qty != 3 {
		t.Errorf("a refused save must leave the deck as it was: %+v", decks)
	}
	// The chosen champion has its own slot, beside the main deck.
	if code := c.do("PUT", "/api/decks/"+id, M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "champion", "qty": 1}, {"key": "tst-001", "zone": "main", "qty": 2}}}, nil); code != 200 {
		t.Errorf("deck with a champion: %d", code)
	}
	c.do("GET", "/api/decks", nil, &decks)
	if len(decks) != 1 || len(decks[0].Cards) != 2 {
		t.Errorf("champion and main copies are two lines: %+v", decks)
	}
	c.do("DELETE", "/api/decks/"+id, nil, nil)
	c.do("GET", "/api/decks", nil, &decks)
	if len(decks) != 0 {
		t.Error("deck not deleted")
	}

	var card M
	if code := c.do("POST", "/api/cards", M{"set": "cn1", "number": "5", "name": "Carte chinoise", "finish": "foil", "manualCents": 2500}, &card); code != 200 || card["key"] != "x-cn1-5" {
		t.Fatalf("off-catalogue: %d %v", code, card)
	}
	if code := c.do("POST", "/api/cards", M{"set": "cn1", "number": "5", "name": "Encore"}, nil); code != 400 {
		t.Errorf("duplicate off-catalogue card: %d", code)
	}
	c.do("POST", "/api/movements", M{"key": "x-cn1-5", "qty": 1, "lang": "ZH"}, nil)
	var sum M
	c.do("GET", "/api/market/summary", nil, &sum)
	if sum["totalCents"] != 2500.0 {
		t.Errorf("a hand-entered quote counts in the total: %v", sum["totalCents"])
	}
}

func TestStaticAndImages(t *testing.T) {
	c, _ := start(t)
	get := func(path string) (int, string, http.Header) {
		resp, err := http.Get(c.url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}
	if code, body, _ := get("/sets/OGN"); code != 200 || body != "<html>app</html>" {
		t.Errorf("a client route must serve the app: %d %q", code, body)
	}
	if code, body, h := get("/assets/a.js"); code != 200 || body != "js" || !strings.Contains(h.Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %d %q %q", code, body, h.Get("Cache-Control"))
	}
	if code, body, _ := get("/images/tst-001.webp"); code != 200 || body != "img" {
		t.Errorf("image: %d %q", code, body)
	}
	if code, _, _ := get("/images/thumb/"); code != 404 {
		t.Errorf("directory listing: %d", code)
	}
	for _, p := range []string{"/images/../riftbound.db", "/images/%2e%2e/riftbound.db", "/riftbound.db"} {
		if _, body, _ := get(p); body == "DB" {
			t.Errorf("%s reaches the database file", p)
		}
	}
	code, body, h := get("/api/export/journal.csv")
	if code != 200 || !strings.HasPrefix(body, "\xEF\xBB\xBFid,date,set") || !strings.Contains(h.Get("Content-Disposition"), "riftbound-journal-2026-12-05.csv") {
		t.Errorf("export: %d %q %v", code, body, h)
	}
}

// The day's value follows every write, even when no screen asks for it afterwards.
func TestWriteRefreshesTheDaysValue(t *testing.T) {
	c, s := start(t)
	if code := c.do("POST", "/api/quick", M{"text": "tst 1 x2", "lang": "EN"}, nil); code != 200 {
		t.Fatal(code)
	}
	if got := testdb.Int(t, s.DB, `SELECT owned_cents FROM portfolio_snapshot WHERE day = '2026-12-05' AND scope = 'all'`); got != 200 {
		t.Errorf("value after the entry = %d, want 200", got)
	}
}

// A card no source knows can get a photo, and only such a card.
func TestOffCatalogueImage(t *testing.T) {
	c, s := start(t)
	var made M
	c.do("POST", "/api/cards", M{"set": "TST", "number": "900", "name": "Mine", "finish": "normal"}, &made)
	key := made["key"].(string)
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}, make([]byte, 64)...)
	put := func(path string, body []byte) int {
		req, _ := http.NewRequest("PUT", c.url+path, bytes.NewReader(body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := put("/api/cards/"+key+"/image?kind=full", jpeg); code != 200 {
		t.Fatalf("full: %d", code)
	}
	if code := put("/api/cards/"+key+"/image?kind=thumb", jpeg); code != 200 {
		t.Fatalf("thumb: %d", code)
	}
	var cat struct{ Cards []cardJSON }
	c.do("GET", "/api/catalog", nil, &cat)
	found := false
	for _, card := range cat.Cards {
		if card.Key == key {
			found = true
			for _, u := range []string{card.Img, card.Thumb} {
				resp, err := http.Get(c.url + u)
				if err != nil || resp.StatusCode != 200 {
					t.Errorf("%q not served", u)
				}
			}
		}
	}
	if !found {
		t.Fatal("card missing")
	}
	if code := put("/api/cards/"+key+"/image?kind=full", []byte("<html>not a picture</html>")); code != 400 {
		t.Errorf("non-image accepted: %d", code)
	}
	if code := put("/api/cards/tst-001/image?kind=full", jpeg); code != 400 {
		t.Errorf("catalogue card accepted: %d", code)
	}
	_ = s
}

// The scanner answers candidates for a photo, and says so plainly while it is not ready.
func TestScan(t *testing.T) {
	c, s := start(t)
	post := func(body []byte) (int, string) {
		resp, err := http.Post(c.url+"/api/scan", "image/jpeg", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 63, 88))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	jpeg.Encode(&pic, img, nil)
	if code, body := post(pic.Bytes()); code != 400 || !strings.Contains(body, "scanner") {
		t.Errorf("not ready: %d %s", code, body)
	}
	os.WriteFile(filepath.Join(s.DataDir, "images", "thumb", "tst-001.jpg"), pic.Bytes(), 0o644)
	s.DB.Exec(`UPDATE card SET image_path = 'images/tst-001.jpg' WHERE riftbound_id = 'tst-001'`)
	if n, err := s.Scan.Build(context.Background(), s.DB, s.DataDir); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if code, body := post(pic.Bytes()); code != 200 || !strings.Contains(body, `"key":"tst-001"`) {
		t.Errorf("scan: %d %s", code, body)
	}
	if code, _ := post([]byte("nope")); code != 400 {
		t.Errorf("garbage accepted: %d", code)
	}
}

func TestBindersKeepTheirCardsInOrder(t *testing.T) {
	c, srv := start(t)
	var made M
	if code := c.do("POST", "/api/binders", M{"name": "Alt"}, &made); code != 200 {
		t.Fatalf("create: %d", code)
	}
	id := itoa(int(made["id"].(float64)))
	if code := c.do("PUT", "/api/binders/"+id, M{"name": "Mes alt", "cards": []string{"tst-009", "tst-001", "tst-009"}}, nil); code != 200 {
		t.Fatalf("save: %d", code)
	}
	var list []binderJSON
	c.do("GET", "/api/binders", nil, &list)
	if len(list) != 1 || list[0].Name != "Mes alt" || len(list[0].Cards) != 2 || list[0].Cards[0] != "tst-009" || list[0].Cards[1] != "tst-001" {
		t.Fatalf("order kept, a card held once: %+v", list)
	}
	// A page is three by three until told otherwise; a save that says nothing about it keeps what it was.
	if list[0].Cols != 3 || list[0].Rows != 3 {
		t.Errorf("page of a new binder: %d x %d", list[0].Cols, list[0].Rows)
	}
	c.do("PUT", "/api/binders/"+id, M{"name": "Mes alt", "cards": []string{"tst-009", "tst-001"}, "cols": 4, "rows": 6}, nil)
	c.do("PUT", "/api/binders/"+id, M{"name": "Mes alt", "cards": []string{"tst-009", "tst-001"}}, nil)
	c.do("GET", "/api/binders", nil, &list)
	if list[0].Cols != 4 || list[0].Rows != 6 {
		t.Errorf("page = %d x %d, want 4 x 6", list[0].Cols, list[0].Rows)
	}
	if code := c.do("PUT", "/api/binders/"+id, M{"name": "Mes alt", "cards": []string{}, "cols": 40, "rows": 3}, nil); code != 400 {
		t.Errorf("a page forty pockets wide: %d", code)
	}
	if code := c.do("PUT", "/api/binders/"+id, M{"name": "Mes alt", "cards": []string{"nope"}}, nil); code != 400 {
		t.Errorf("unknown card: %d", code)
	}
	if code := c.do("PUT", "/api/binders/"+id, M{"name": " ", "cards": []string{}}, nil); code != 400 {
		t.Errorf("nameless binder: %d", code)
	}
	c.do("GET", "/api/binders", nil, &list)
	if len(list[0].Cards) != 2 {
		t.Errorf("a refused save must leave the binder as it was: %+v", list)
	}
	if code := c.do("PUT", "/api/binders/999", M{"name": "x", "cards": []string{}}, nil); code != 404 {
		t.Errorf("unknown binder: %d", code)
	}
	c.do("DELETE", "/api/binders/"+id, nil, nil)
	c.do("GET", "/api/binders", nil, &list)
	if len(list) != 0 {
		t.Error("binder not deleted")
	}
	var left int
	srv.DB.QueryRow(`SELECT COUNT(*) FROM binder_card`).Scan(&left)
	if left != 0 {
		t.Errorf("%d cards left behind by a deleted binder", left)
	}
}

func TestPushSubscriptions(t *testing.T) {
	c, _ := start(t)
	var info pushInfoJSON
	c.do("GET", "/api/push", nil, &info)
	if len(info.Key) < 80 || info.Devices != 0 {
		t.Fatalf("info = %+v", info)
	}
	if code := c.do("POST", "/api/push/subscribe", M{"endpoint": "http://plain.example/x"}, nil); code != 400 {
		t.Errorf("incomplete subscription: %d", code)
	}
	if code := c.do("POST", "/api/push/test", M{}, nil); code != 400 {
		t.Errorf("test without a device: %d", code)
	}
	sub := M{"endpoint": "https://push.example/abc", "keys": M{"p256dh": "k", "auth": "a"}}
	if code := c.do("POST", "/api/push/subscribe", sub, nil); code != 200 {
		t.Fatalf("subscribe: %d", code)
	}
	c.do("GET", "/api/push", nil, &info)
	if info.Devices != 1 {
		t.Errorf("devices = %d", info.Devices)
	}
	c.do("POST", "/api/push/unsubscribe", sub, nil)
	c.do("GET", "/api/push", nil, &info)
	if info.Devices != 0 {
		t.Errorf("devices after leaving = %d", info.Devices)
	}
}

func TestWatchAboveItsPriceIsANotice(t *testing.T) {
	c, _ := start(t) // tst-001 sells 1,00 € on average and is offered from 0,80 €
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 1}, nil)
	var list []watchJSON
	if code := c.do("PUT", "/api/watches/tst-001", M{"minCents": 500}, nil); code != 200 {
		t.Fatalf("put: %d", code)
	}
	c.do("GET", "/api/watches", nil, &list)
	if len(list) != 1 || list[0].MinCents != 500 || list[0].AlertCents != nil {
		t.Fatalf("under the price asked, nothing to tell: %+v", list)
	}
	c.do("PUT", "/api/watches/tst-001", M{"minCents": 80}, nil)
	c.do("GET", "/api/watches", nil, &list)
	if w := list[0]; w.AlertCents == nil || *w.AlertCents != 80 || w.AlertSeen {
		t.Fatalf("notice = %+v", w)
	}
	c.do("POST", "/api/watches/seen", M{}, nil)
	c.do("GET", "/api/watches", nil, &list)
	if !list[0].AlertSeen {
		t.Errorf("after reading: %+v", list[0])
	}
	c.do("PUT", "/api/watches/tst-001", M{"minCents": nil}, nil)
	c.do("GET", "/api/watches", nil, &list)
	if len(list) != 0 {
		t.Errorf("an empty price removes the watch: %+v", list)
	}
	if code := c.do("PUT", "/api/watches/nope-1", M{"minCents": 80}, nil); code != 404 {
		t.Errorf("unknown card: %d", code)
	}
}

func TestBackupDownloadIsADatabase(t *testing.T) {
	c, _ := start(t)
	res, err := http.Get(c.url + "/api/backup")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	head := make([]byte, 16)
	io.ReadFull(res.Body, head)
	if res.StatusCode != 200 || string(head[:15]) != "SQLite format 3" || !strings.Contains(res.Header.Get("Content-Disposition"), "riftbound-2026-12-05.db") {
		t.Errorf("status %d, head %q, disposition %q", res.StatusCode, head, res.Header.Get("Content-Disposition"))
	}
}

func TestDraftsSurviveOnTheServer(t *testing.T) {
	c, _ := start(t)
	var got struct {
		Value json.RawMessage `json:"value"`
	}
	c.do("GET", "/api/drafts/scan", nil, &got)
	if string(got.Value) != "null" {
		t.Fatalf("nothing kept yet: %s", got.Value)
	}
	if code := c.do("PUT", "/api/drafts/scan", []M{{"key": "tst-001", "qty": 2}}, nil); code != 200 {
		t.Fatalf("put: %d", code)
	}
	c.do("GET", "/api/drafts/scan", nil, &got)
	if string(got.Value) != `[{"key":"tst-001","qty":2}]` {
		t.Errorf("kept = %s", got.Value)
	}
	c.do("PUT", "/api/drafts/scan", []M{}, nil)
	c.do("GET", "/api/drafts/scan", nil, &got)
	if string(got.Value) != "[]" {
		t.Errorf("replaced = %s", got.Value)
	}
	if code := c.do("PUT", "/api/drafts/other", []M{}, nil); code != 404 {
		t.Errorf("unknown draft: %d", code)
	}
	req, _ := http.NewRequest("PUT", c.url+"/api/drafts/scan", strings.NewReader("{not json"))
	res, _ := http.DefaultClient.Do(req)
	if res.StatusCode != 400 {
		t.Errorf("garbage: %d", res.StatusCode)
	}
}

func TestProfitComparesWhatWasPaidWithTodaysQuotes(t *testing.T) {
	c, _ := start(t) // tst-001 is quoted 1,00 €
	var m struct {
		ID        int64 `json:"id"`
		PaidCents *int  `json:"paidCents"`
	}
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 2, "paidCents": 300, "origin": "achat"}, &m)
	if m.PaidCents == nil || *m.PaidCents != 300 {
		t.Fatalf("the entry keeps its price: %+v", m)
	}
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 1}, nil) // no price: left out
	var p profitJSON
	c.do("GET", "/api/profit", nil, &p)
	if p.PaidCents != 300 || p.ValueCents != 200 || len(p.Lines) != 1 || p.Lines[0].Key != "tst-001" || p.Lines[0].Qty != 2 || p.Lines[0].Origin != "achat" {
		t.Fatalf("profit = %+v", p)
	}
	if code := c.do("PUT", "/api/purchases/movement/"+itoa(int(m.ID)), M{"cents": 150}, nil); code != 200 {
		t.Fatalf("correcting the price: %d", code)
	}
	c.do("GET", "/api/profit", nil, &p)
	if p.PaidCents != 150 || p.ValueCents != 200 {
		t.Errorf("after the correction: %+v", p)
	}
	var moves []struct {
		ID        int64 `json:"id"`
		PaidCents *int  `json:"paidCents"`
	}
	c.do("GET", "/api/movements?limit=5", nil, &moves)
	if len(moves) != 2 || moves[1].PaidCents == nil || *moves[1].PaidCents != 150 || moves[0].PaidCents != nil {
		t.Errorf("the journal shows the price: %+v", moves)
	}
	// An entry undone is no purchase any more.
	c.do("POST", "/api/movements/"+itoa(int(m.ID))+"/undo", nil, nil)
	c.do("GET", "/api/profit", nil, &p)
	if p.PaidCents != 0 || len(p.Lines) != 0 {
		t.Errorf("after undoing: %+v", p)
	}
	if code := c.do("PUT", "/api/purchases/movement/99999", M{"cents": 100}, nil); code != 404 {
		t.Errorf("unknown entry: %d", code)
	}
	if code := c.do("PUT", "/api/purchases/other/1", M{"cents": 100}, nil); code != 404 {
		t.Errorf("unknown kind: %d", code)
	}
}

// A sale says what came in: the copies sold leave the purchases they came from, oldest first, and
// what they brought over what they cost is the gain made.
func TestSalesMakeTheGainReal(t *testing.T) {
	c, _ := start(t) // tst-001 is quoted 1,00 €
	var a, b, sold struct {
		ID            int64 `json:"id"`
		ReceivedCents *int  `json:"receivedCents"`
		Origin        string
	}
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 1, "paidCents": 2000, "origin": "achat"}, &a)
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 3, "paidCents": 6000, "origin": "achat"}, &b)
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": -3, "receivedCents": 10500, "origin": "vente"}, &sold)
	if sold.ReceivedCents == nil || *sold.ReceivedCents != 10500 || sold.Origin != "vente" {
		t.Fatalf("the sale keeps its price: %+v", sold)
	}
	var p profitJSON
	c.do("GET", "/api/profit", nil, &p)
	// Sold: the copy of the first line and two of the second, 2000 + 2 × 2000.
	if len(p.Sales) != 1 || p.Sales[0].ReceivedCents != 10500 || p.Sales[0].CostCents == nil || *p.Sales[0].CostCents != 6000 || p.Sales[0].Qty != 3 {
		t.Fatalf("sales = %+v", p.Sales)
	}
	if p.ReceivedCents != 10500 || p.SoldCostCents != 6000 {
		t.Errorf("realised = %d for %d", p.ReceivedCents, p.SoldCostCents)
	}
	// Still held: one copy of the second line, at its share of the price.
	if len(p.Lines) != 1 || p.Lines[0].ID != b.ID || p.Lines[0].Qty != 1 || p.Lines[0].PaidCents != 2000 || p.PaidCents != 2000 || p.ValueCents != 100 {
		t.Fatalf("held = %+v (paid %d, value %d)", p.Lines, p.PaidCents, p.ValueCents)
	}

	// A removal entered as a correction becomes a sale once its price is said.
	var fix struct{ ID int64 }
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": -1, "origin": "correction"}, &fix)
	if code := c.do("PUT", "/api/sales/"+itoa(int(fix.ID)), M{"cents": 3500}, nil); code != 200 {
		t.Fatalf("pricing a removal: %d", code)
	}
	c.do("GET", "/api/profit", nil, &p)
	if len(p.Sales) != 2 || p.ReceivedCents != 14000 || p.SoldCostCents != 8000 || len(p.Lines) != 0 {
		t.Fatalf("after the second sale: %+v", p)
	}
	var moves []struct {
		ID            int64 `json:"id"`
		Origin        string
		ReceivedCents *int `json:"receivedCents"`
	}
	c.do("GET", "/api/movements?limit=1", nil, &moves)
	if len(moves) != 1 || moves[0].Origin != "vente" || moves[0].ReceivedCents == nil || *moves[0].ReceivedCents != 3500 {
		t.Errorf("the journal shows the sale: %+v", moves)
	}
	if code := c.do("PUT", "/api/sales/"+itoa(int(a.ID)), M{"cents": 100}, nil); code != 404 {
		t.Errorf("an entry is no sale: %d", code)
	}

	// Copies whose price was never said: what they cost is not known, and the sale stays out of the gain.
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 1}, nil)
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": -1, "receivedCents": 900, "origin": "vente"}, nil)
	c.do("GET", "/api/profit", nil, &p)
	if len(p.Sales) != 3 || p.Sales[0].CostCents != nil || p.ReceivedCents != 14000 || p.UnknownSales != 1 {
		t.Errorf("a sale of unknown cost: %+v", p)
	}
}

func TestABoxAlreadyOpenedIsAddedAndTakenOff(t *testing.T) {
	c, srv := start(t)
	srv.DB.Exec(`INSERT INTO product (id, name) VALUES (7, 'Booster Box')`)
	var made M
	if code := c.do("POST", "/api/products/7/holdings", M{"opened": true}, &made); code != 200 {
		t.Fatalf("a box opened long ago, nothing listed inside: %d", code)
	}
	var state string
	srv.DB.QueryRow(`SELECT state FROM product_holding`).Scan(&state)
	if state != "opened" {
		t.Errorf("state = %q", state)
	}
	if code := c.do("DELETE", "/api/product-holdings/"+itoa(int(made["id"].(float64))), nil, nil); code != 200 {
		t.Errorf("taking an opened box off: %d", code)
	}
	// A sealed one whose cards are not known is opened the same way.
	c.do("POST", "/api/products/7/holdings", M{}, &made)
	if code := c.do("POST", "/api/product-holdings/"+itoa(int(made["id"].(float64)))+"/open", M{"cards": false}, nil); code != 200 {
		t.Errorf("opening without cards: %d", code)
	}
}

func TestAChinesePromoSoldOnCardmarketIsShownAsAPromoWithItsCardsPicture(t *testing.T) {
	c, srv := start(t) // tst-001 has a picture
	// The foil promo of tst-001 known from its Chinese printing alone, without a picture, then attached to a product.
	if _, err := srv.DB.Exec(`INSERT INTO card (riftbound_id, set_id, collector_number, number_int, name, variant, is_base, source, updated_on)
		SELECT 'tst-001-promo', set_id, collector_number, number_int, name, 'Promo (Chinese)', 0, 'openrift', updated_on FROM card WHERE riftbound_id = 'tst-001'`); err != nil {
		t.Fatal(err)
	}
	srv.DB.Exec(`UPDATE card SET image_path = 'images/tst-001.webp' WHERE riftbound_id = 'tst-001'`)
	srv.DB.Exec(`INSERT INTO card_finish (card_id, finish, cardmarket_id) SELECT id, 'foil', 4242 FROM card WHERE riftbound_id = 'tst-001-promo'`)
	var cat struct{ Cards []cardJSON }
	c.do("GET", "/api/catalog", nil, &cat)
	for _, k := range cat.Cards {
		if k.Key == "tst-001-promo" {
			if k.Variant != "Promo" || k.Img != "/images/tst-001.webp" {
				t.Errorf("variant %q, picture %q", k.Variant, k.Img)
			}
			return
		}
	}
	t.Fatal("card not listed")
}

func TestTextsByCardAndLanguage(t *testing.T) {
	c, s := start(t)
	err := catalogue.ImportTexts(context.Background(), s.DB, []catalogue.Text{
		{Card: "Annie, Fiery", Lang: "EN", Name: "Annie, Fiery", Rules: "Your spells deal 1 Bonus Damage."},
		{Card: "Annie, Fiery", Lang: "TC", Name: "安妮, 火爆", Rules: "你的法術和技能造成1點額外傷害。"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]struct{ Name, Rules string }
	if code := c.do("GET", "/api/texts", nil, &got); code != 200 {
		t.Fatalf("status %d", code)
	}
	if tc := got["Annie, Fiery"]["TC"]; tc.Name != "安妮, 火爆" || tc.Rules == "" || got["Annie, Fiery"]["EN"].Name != "Annie, Fiery" {
		t.Errorf("texts = %+v", got)
	}
	// A source that gives no text leaves the translations in place.
	if err := catalogue.ImportTexts(context.Background(), s.DB, nil); err != nil {
		t.Fatal(err)
	}
	got = nil
	c.do("GET", "/api/texts", nil, &got)
	if len(got) != 1 {
		t.Errorf("after an empty import: %d cards, want 1", len(got))
	}
}

func TestAdviceOverHTTP(t *testing.T) {
	c, s := start(t)
	var flags map[string]string
	if code := c.do("PUT", "/api/meta-flags/tst-001", M{"note": "top 8"}, nil); code != 200 {
		t.Fatalf("flag: %d", code)
	}
	c.do("GET", "/api/meta-flags", nil, &flags)
	if flags["tst-001"] != "2026-12-05" {
		t.Fatalf("flags = %v", flags)
	}
	c.do("DELETE", "/api/meta-flags/tst-001", nil, nil)
	flags = nil
	c.do("GET", "/api/meta-flags", nil, &flags)
	if len(flags) != 0 {
		t.Fatalf("still flagged: %v", flags)
	}
	if code := c.do("PUT", "/api/meta-flags/nope-999", M{}, nil); code != 404 {
		t.Errorf("unknown card: %d", code)
	}

	if code := c.do("PUT", "/api/sets/TST/rotation", M{"date": "2028-01-01"}, nil); code != 200 {
		t.Fatalf("rotation: %d", code)
	}
	if n := testdb.Int(t, s.DB, `SELECT COUNT(*) FROM card_set WHERE code = 'TST' AND rotates_on = '2028-01-01'`); n != 1 {
		t.Fatal("rotation not saved")
	}
	var sets []struct {
		Code      string
		RotatesOn string `json:"rotatesOn"`
	}
	c.do("GET", "/api/sets", nil, &sets)
	if len(sets) == 0 || sets[0].Code != "TST" || sets[0].RotatesOn != "2028-01-01" {
		t.Errorf("sets = %+v", sets)
	}
	c.do("PUT", "/api/sets/TST/rotation", M{"date": nil}, nil)
	if n := testdb.Int(t, s.DB, `SELECT COUNT(*) FROM card_set WHERE code = 'TST' AND rotates_on = ''`); n != 1 {
		t.Fatal("rotation not erased: an erased day is kept as '', so the defaults never put it back")
	}
	if code := c.do("PUT", "/api/sets/TST/rotation", M{"date": "bientôt"}, nil); code != 400 {
		t.Errorf("a date that is not one: %d", code)
	}

	var mv struct{ ID int64 }
	c.do("POST", "/api/movements", M{"key": "tst-001", "qty": 2}, &mv)
	resale := fmt.Sprintf("/api/purchases/movement/%d/resale", mv.ID)
	if code := c.do("PUT", resale, M{"forResale": true}, nil); code != 404 {
		t.Errorf("for resale without a price paid: %d, want 404", code)
	}
	c.do("PUT", fmt.Sprintf("/api/purchases/movement/%d", mv.ID), M{"cents": 300}, nil)
	if code := c.do("PUT", resale, M{"forResale": true}, nil); code != 200 {
		t.Fatalf("for resale: %d", code)
	}
	var list []struct {
		ID        int64
		ForResale bool `json:"forResale"`
	}
	c.do("GET", "/api/movements", nil, &list)
	found := false
	for _, m := range list {
		if m.ID == mv.ID {
			found = m.ForResale
		}
	}
	if !found {
		t.Errorf("forResale not in the journal: %+v", list)
	}

	if code := c.do("PUT", "/api/advice/fees", M{"basisPoints": 800, "fixedCents": 100}, nil); code != 200 {
		t.Fatalf("fees: %d", code)
	}
	var adv struct {
		Buy, Sell    []any
		Records      []struct{ After, Total int }
		FirstReading string `json:"firstReading"`
		FullFrom     string `json:"fullFrom"`
		Fees         struct{ BasisPoints, FixedCents int }
	}
	if code := c.do("GET", "/api/advice", nil, &adv); code != 200 {
		t.Fatalf("advice: %d", code)
	}
	if adv.Buy == nil || adv.Sell == nil || len(adv.Records) != 2 || adv.FirstReading != "2026-12-05" ||
		adv.FullFrom != "2027-01-04" || adv.Fees.BasisPoints != 800 || adv.Fees.FixedCents != 100 {
		t.Errorf("advice = %+v", adv)
	}
}
