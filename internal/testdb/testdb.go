// Package testdb builds a small, known catalogue for tests.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"riftbound/internal/catalogue"
	"riftbound/internal/store"
)

const Day1, Day2, Day3 = "2026-12-05", "2026-12-06", "2026-12-07"

func Open(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func intp(n int) *int { return &n }

// Seed imports set TST (12 base cards: 001-008 Common in normal and foil, 009-012 Rare in foil only),
// the alternate art tst-007a, and the annex set PRM with two promos. Every finish gets a Cardmarket id.
func Seed(t *testing.T, db *sql.DB) {
	t.Helper()
	var cards []catalogue.Card
	id := 1000
	add := func(set, num, rarity, variant string, total *int, finishes ...string) {
		id++
		n := 0
		fmt.Sscanf(num, "%d", &n)
		c := catalogue.Card{Key: lower(set) + "-" + num, SetCode: set, Number: num, NumberInt: intp(n), SetTotal: total,
			Name: "Card " + set + " " + num, Type: "Unit", Rarity: rarity, Variant: variant, Domains: []string{"Fury"},
			Finishes: finishes, CardmarketID: intp(id), Source: "openrift"}
		c.AlternateArt = variant == "Alt Art"
		cards = append(cards, c)
	}
	for n := 1; n <= 12; n++ {
		if n <= 8 {
			add("TST", fmt.Sprintf("%03d", n), "Common", "Standard", intp(12), "normal", "foil")
		} else {
			add("TST", fmt.Sprintf("%03d", n), "Rare", "Standard", intp(12), "foil")
		}
	}
	add("TST", "007a", "Showcase", "Alt Art", intp(12), "foil")
	add("PRM", "001", "Promo", "Promo", nil, "foil")
	add("PRM", "002", "Promo", "Promo", nil, "foil")
	sets := []catalogue.Set{{Code: "TST", Name: "Test Set", ReleasedOn: "2026-01-01"}, {Code: "PRM", Name: "Promos"}}
	if _, err := catalogue.Import(context.Background(), db, sets, cards, Day1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE card_finish SET cardmarket_id = (SELECT cm_hint FROM card WHERE card.id = card_finish.card_id)`); err != nil {
		t.Fatal(err)
	}
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// Price records a quote for one card finish on one day.
func Price(t *testing.T, db *sql.DB, key, finish, day string, cents, low int) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO price_point (item_kind, item_id, source, day, price_cents, low_cents)
		SELECT 'card', cf.id, 'cardmarket', ?, ?, ? FROM card_finish cf JOIN card c ON c.id = cf.card_id
		WHERE c.riftbound_id = ? AND cf.finish = ?
		ON CONFLICT DO UPDATE SET price_cents = excluded.price_cents, low_cents = excluded.low_cents`, day, cents, low, key, finish)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("Price(%s,%s): no such finish", key, finish)
	}
}

// Int runs a query returning one integer.
func Int(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n sql.NullInt64
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return int(n.Int64)
}

// Owned is the stock of one card, every finish and language together.
func Owned(t *testing.T, db *sql.DB, key string) int {
	t.Helper()
	return Int(t, db, `SELECT COALESCE(SUM(h.qty),0) FROM holding h JOIN card_finish cf ON cf.id=h.card_finish_id
		JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id=?`, key)
}
