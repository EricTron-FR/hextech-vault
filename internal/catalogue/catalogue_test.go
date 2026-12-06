package catalogue

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"riftbound/internal/store"
)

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

func std(set string, n int, rarity string, finishes ...string) Card {
	num := fmt.Sprintf("%03d", n)
	return Card{Key: fmt.Sprintf("%s-%s", lower(set), num), SetCode: set, Number: num, NumberInt: intp(n), SetTotal: intp(12),
		Name: "Card " + num, Type: "Unit", Rarity: rarity, Variant: "Standard", Finishes: finishes, Source: "openrift"}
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

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func mustImport(t *testing.T, db *sql.DB, sets []Set, cards []Card) Stats {
	t.Helper()
	st, err := Import(context.Background(), db, sets, cards, "2026-12-05")
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBaseFinish(t *testing.T) {
	both := []string{"normal", "foil"}
	cases := []struct {
		rarity   string
		finishes []string
		want     string
	}{
		{"Common", both, "normal"},
		{"Uncommon", both, "normal"},
		{"Rare", []string{"foil"}, "foil"},
		{"Epic", []string{"foil"}, "foil"},
		{"Showcase", []string{"foil"}, "foil"},
		{"Rare", both, "foil"},
		{"Rare", []string{"normal"}, "normal"},
		{"Common", []string{"foil"}, "foil"},
	}
	for _, c := range cases {
		if got := BaseFinish(c.rarity, c.finishes); got != c.want {
			t.Errorf("BaseFinish(%s, %v) = %s, want %s", c.rarity, c.finishes, got, c.want)
		}
	}
}

func testSet() ([]Set, []Card) {
	sets := []Set{{Code: "TST", Name: "Test", ReleasedOn: "2026-01-01"}}
	var cards []Card
	for n := 1; n <= 12; n++ {
		cards = append(cards, std("TST", n, "Common", "normal", "foil"))
	}
	alt := std("TST", 7, "Showcase", "foil")
	alt.Key, alt.Number, alt.Variant, alt.AlternateArt = "tst-007a", "007a", "Alt Art", true
	ovn := std("TST", 13, "Showcase", "foil")
	ovn.Variant, ovn.Overnumbered = "Overnumbered", true
	sig := std("TST", 13, "Showcase", "foil")
	sig.Key, sig.Number, sig.Variant, sig.Overnumbered, sig.Signature = "tst-013*", "013*", "Overnumbered", true, true
	stray := std("TST", 999, "Common", "normal") // numbered beyond the set total
	rune := Card{Key: "tst-r01", SetCode: "TST", Number: "R01", Name: "Fury Rune", Type: "Rune", Rarity: "Common",
		Variant: "Standard", Finishes: []string{"normal"}, Source: "openrift"}
	return sets, append(cards, alt, ovn, sig, stray, rune)
}

func TestImportBaseSetIgnoresVariants(t *testing.T) {
	db := openDB(t)
	sets, cards := testSet()
	st := mustImport(t, db, sets, cards)
	if st.Sets != 1 || st.Cards != 17 || st.NewCards != 17 {
		t.Errorf("stats = %+v", st)
	}
	if n := count(t, db, `SELECT base_size FROM card_set WHERE code='TST'`); n != 12 {
		t.Errorf("base_size = %d, want 12", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1`); n != 12 {
		t.Errorf("%d base cards, want 12", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1 AND riftbound_id IN ('tst-007a','tst-013','tst-013*','tst-999','tst-r01')`); n != 0 {
		t.Errorf("%d variants flagged as base, want 0", n)
	}
	var number, released string
	var numberInt, sig int
	db.QueryRow(`SELECT collector_number, number_int, signature FROM card WHERE riftbound_id='tst-013*'`).Scan(&number, &numberInt, &sig)
	db.QueryRow(`SELECT released_on FROM card_set WHERE code='TST'`).Scan(&released)
	if number != "013*" || numberInt != 13 || sig != 1 || released != "2026-01-01" {
		t.Errorf("tst-013*: number=%q int=%d sig=%d ; released=%q", number, numberInt, sig, released)
	}
}

func TestImportSmallSetHasNoBase(t *testing.T) {
	db := openDB(t)
	var cards []Card
	for n := 1; n <= 4; n++ {
		c := std("WRLD25", n, "Showcase", "foil")
		c.SetTotal = intp(4)
		cards = append(cards, c)
	}
	mustImport(t, db, []Set{{Code: "WRLD25", Name: "Worlds"}}, cards)
	if n := count(t, db, `SELECT count(*) FROM card_set WHERE code='WRLD25' AND base_size IS NULL`); n != 1 {
		t.Error("base_size should be NULL for a 4-card set")
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1`); n != 0 {
		t.Errorf("%d base cards, want 0", n)
	}
}

func TestImportCreatesOnlyExistingFinishes(t *testing.T) {
	db := openDB(t)
	rare := std("TST", 1, "Rare", "foil")
	rare.CardmarketID, rare.TCGPlayerID, rare.Domains = intp(847455), intp(653053), []string{"Calm", "Mind"}
	common := std("TST", 2, "Common", "normal", "foil")
	mustImport(t, db, []Set{{Code: "TST", Name: "Test"}}, []Card{rare, common})

	var finish, baseFinish, domains, source string
	var hint, tcg int
	err := db.QueryRow(`SELECT cf.finish, c.base_finish, c.cm_hint, cf.tcgplayer_id, c.domains, c.source
	                    FROM card c JOIN card_finish cf ON cf.card_id=c.id WHERE c.riftbound_id='tst-001'`).
		Scan(&finish, &baseFinish, &hint, &tcg, &domains, &source)
	if err != nil {
		t.Fatal(err)
	}
	if finish != "foil" || baseFinish != "foil" || hint != 847455 || tcg != 653053 || domains != `["Calm","Mind"]` || source != "openrift" {
		t.Errorf("finish=%s base=%s hint=%d tcg=%d domains=%s source=%s", finish, baseFinish, hint, tcg, domains, source)
	}
	if n := count(t, db, `SELECT count(*) FROM card_finish cf JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id='tst-001'`); n != 1 {
		t.Errorf("rare has %d finishes, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card_finish cf JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id='tst-002'`); n != 2 {
		t.Errorf("common has %d finishes, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE riftbound_id='tst-002' AND base_finish='normal' AND cm_hint IS NULL`); n != 1 {
		t.Error("common should have base_finish normal and no hint")
	}
}

func TestImportIsIdempotent(t *testing.T) {
	db := openDB(t)
	sets, cards := testSet()
	mustImport(t, db, sets, cards)
	before := [3]int{count(t, db, `SELECT count(*) FROM card`), count(t, db, `SELECT count(*) FROM card_finish`), count(t, db, `SELECT count(*) FROM card_set`)}
	st := mustImport(t, db, sets, cards)
	after := [3]int{count(t, db, `SELECT count(*) FROM card`), count(t, db, `SELECT count(*) FROM card_finish`), count(t, db, `SELECT count(*) FROM card_set`)}
	if before != after || st.NewCards != 0 {
		t.Errorf("before=%v after=%v NewCards=%d", before, after, st.NewCards)
	}
}

func TestImportKeepsUserFieldsAndMissingCards(t *testing.T) {
	db := openDB(t)
	sets, cards := testSet()
	mustImport(t, db, sets, cards)
	if _, err := db.Exec(`UPDATE card_set SET hidden=1; UPDATE card SET image_path='images/x.webp' WHERE riftbound_id='tst-001'`); err != nil {
		t.Fatal(err)
	}
	renamed := cards[0]
	renamed.Name = "Renamed"
	mustImport(t, db, []Set{{Code: "TST", Name: "Test v2"}}, []Card{renamed}) // every other card is missing from this call

	if n := count(t, db, `SELECT count(*) FROM card`); n != 17 {
		t.Errorf("%d cards left, want 17: the collector never deletes a card", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card_set WHERE hidden=1 AND name='Test v2' AND released_on='2026-01-01' AND base_size=12`); n != 1 {
		t.Error("hidden / released_on / base_size should survive, name should update")
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE riftbound_id='tst-001' AND image_path='images/x.webp' AND name='Renamed'`); n != 1 {
		t.Error("image_path should survive and name should update")
	}
}

func TestImportRollsBackOnBadCard(t *testing.T) {
	db := openDB(t)
	sets, cards := testSet()
	cards = append(cards, Card{Key: "tst-bad", SetCode: "TST", Number: "bad", Name: "No finish", Source: "openrift"})
	if _, err := Import(context.Background(), db, sets, cards, "2026-12-05"); err == nil {
		t.Fatal("want an error for a card without any finish")
	}
	if n := count(t, db, `SELECT count(*) FROM card`); n != 0 {
		t.Errorf("%d cards written despite the error, want 0", n)
	}
}

func TestImportToleratesMissingNumberInt(t *testing.T) {
	db := openDB(t)
	c := std("TST", 1, "Common", "normal")
	c.NumberInt = nil
	mustImport(t, db, nil, []Card{c})
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1`); n != 0 {
		t.Errorf("%d base cards, want 0", n)
	}
}

func TestImportBaseSizeIsThePrintedTotal(t *testing.T) {
	db := openDB(t)
	var cards []Card
	for n := 1; n <= 12; n++ {
		if n != 5 { // the source does not list number 5 yet
			cards = append(cards, std("TST", n, "Common", "normal"))
		}
	}
	mustImport(t, db, nil, cards)
	if n := count(t, db, `SELECT base_size FROM card_set WHERE code='TST'`); n != 12 {
		t.Errorf("base_size = %d, want 12: the printed total, not the count of known cards", n)
	}
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1`); n != 11 {
		t.Errorf("%d base cards, want 11", n)
	}
	// A later import without totals (another source) keeps the size and still flags its cards.
	late := std("TST", 5, "Common", "normal")
	late.SetTotal = nil
	mustImport(t, db, nil, []Card{late})
	if n := count(t, db, `SELECT count(*) FROM card WHERE is_base=1`); n != 12 {
		t.Errorf("%d base cards after the late card, want 12", n)
	}
	if n := count(t, db, `SELECT base_size FROM card_set WHERE code='TST'`); n != 12 {
		t.Errorf("base_size = %d after an import without totals, want 12", n)
	}
}
