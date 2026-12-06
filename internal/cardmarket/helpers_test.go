package cardmarket

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"riftbound/internal/catalogue"
	"riftbound/internal/store"
)

const day1, day2 = "2026-12-05", "2026-12-06"

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func intp(n int) *int { return &n }

func card(key, rarity string, hint int, finishes ...string) catalogue.Card {
	c := catalogue.Card{Key: key, SetCode: "OGN", Number: key[4:], Name: key, Rarity: rarity, Variant: "Standard",
		Finishes: finishes, Source: "openrift"}
	if hint != 0 {
		c.CardmarketID = intp(hint)
	}
	return c
}

func importCards(t *testing.T, db *sql.DB, cards ...catalogue.Card) {
	t.Helper()
	if _, err := catalogue.Import(context.Background(), db, nil, cards, day1); err != nil {
		t.Fatal(err)
	}
}

// fixtures serves the three testdata files the way the Cardmarket bucket does.
func fixtures(t *testing.T, override map[string]string, status int) *Client {
	t.Helper()
	files := map[string]string{
		"/priceGuide/price_guide_22.json":          "price_guide.json",
		"/productList/products_singles_22.json":    "singles.json",
		"/productList/products_nonsingles_22.json": "nonsingles.json",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != 0 {
			http.Error(w, "refused", status)
			return
		}
		if body, ok := override[r.URL.Path]; ok {
			w.Write([]byte(body))
			return
		}
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, Game: 22}
}

func snapshot(t *testing.T) *Snapshot {
	t.Helper()
	snap, err := fixtures(t, nil, 0).Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n sql.NullInt64
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return int(n.Int64)
}

// linked returns the card key a product is attached to and how, "" when unattached.
func linked(t *testing.T, db *sql.DB, idProduct int) (key, kind string) {
	t.Helper()
	var k, m sql.NullString
	err := db.QueryRow(`SELECT c.riftbound_id, p.match_kind FROM cardmarket_product p
	                    LEFT JOIN card c ON c.id = p.card_id WHERE p.id_product = ?`, idProduct).Scan(&k, &m)
	if err != nil {
		t.Fatalf("product %d: %v", idProduct, err)
	}
	return k.String, m.String
}
