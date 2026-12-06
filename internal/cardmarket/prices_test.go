package cardmarket

import (
	"database/sql"
	"testing"
)

func f(v float64) *float64 { return &v }

type point struct {
	price          int
	low            sql.NullInt64
	carried, susp  int
	currency, kind string
}

// pointOf reads the price point of a card finish for a day; ok is false when there is none.
func pointOf(t *testing.T, db *sql.DB, cardKey, finish, day string) (p point, ok bool) {
	t.Helper()
	err := db.QueryRow(`
		SELECT pp.price_cents, pp.low_cents, pp.carried, pp.suspect, pp.currency, pp.item_kind
		FROM price_point pp
		JOIN card_finish cf ON cf.id = pp.item_id AND pp.item_kind = 'card'
		JOIN card c ON c.id = cf.card_id
		WHERE c.riftbound_id = ? AND cf.finish = ? AND pp.day = ? AND pp.source = 'cardmarket'`,
		cardKey, finish, day).Scan(&p.price, &p.low, &p.carried, &p.susp, &p.currency, &p.kind)
	if err == sql.ErrNoRows {
		return p, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return p, true
}

func mustRecord(t *testing.T, db *sql.DB, snap *Snapshot, day string) PriceStats {
	t.Helper()
	st, err := RecordPrices(ctx, db, snap, day)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// scorcher sets up Blazing Scorcher (both finishes) attached to product 845712.
func scorcher(t *testing.T, db *sql.DB) *Snapshot {
	t.Helper()
	importCards(t, db, card("ogn-001", "Common", 845712, "normal", "foil"))
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	return snap
}

func withQuote(snap *Snapshot, q Quote) *Snapshot {
	cp := *snap
	cp.Quotes = map[int]Quote{}
	for k, v := range snap.Quotes {
		cp.Quotes[k] = v
	}
	cp.Quotes[q.ID] = q
	return &cp
}

func TestRecordPricesNormalAndFoil(t *testing.T) {
	db := openDB(t)
	st := mustRecord(t, db, scorcher(t, db), day1)
	n, ok := pointOf(t, db, "ogn-001", "normal", day1)
	if !ok || n.price != 7 || n.low.Int64 != 2 || n.carried != 0 || n.susp != 0 || n.currency != "EUR" {
		t.Errorf("normal = %+v (found %v)", n, ok)
	}
	fo, ok := pointOf(t, db, "ogn-001", "foil", day1)
	if !ok || fo.price != 24 || fo.low.Int64 != 2 {
		t.Errorf("foil = %+v (found %v)", fo, ok)
	}
	// 2 card finishes + 2 sealed products.
	if st.Fresh != 4 || st.Carried != 0 || st.Suspect != 0 || st.Unpriced != 0 {
		t.Errorf("stats = %+v", st)
	}
}

func TestFoilOnlyCard(t *testing.T) {
	db := openDB(t)
	importCards(t, db, card("ogn-303*", "Showcase", 847508, "foil"))
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	mustRecord(t, db, snap, day1)
	p, ok := pointOf(t, db, "ogn-303*", "foil", day1)
	if !ok || p.price != 257224 || p.low.Int64 != 98000 {
		t.Errorf("foil = %+v (found %v)", p, ok)
	}
	if n := count(t, db, `SELECT count(*) FROM price_point WHERE item_kind='card'`); n != 1 {
		t.Errorf("%d card price points, want 1", n)
	}
}

func TestZeroTrendWritesNothing(t *testing.T) {
	db := openDB(t)
	snap := withQuote(scorcher(t, db), Quote{ID: 845712, Trend: f(0), Low: f(0.02), TrendFoil: f(0.24), LowFoil: f(0)})
	st := mustRecord(t, db, snap, day1)
	if _, ok := pointOf(t, db, "ogn-001", "normal", day1); ok {
		t.Error("a zero trend must not produce a price point")
	}
	fo, ok := pointOf(t, db, "ogn-001", "foil", day1)
	if !ok || fo.price != 24 || fo.low.Valid {
		t.Errorf("foil = %+v (found %v): a zero low must be stored as NULL", fo, ok)
	}
	if st.Unpriced != 1 {
		t.Errorf("Unpriced = %d, want 1", st.Unpriced)
	}
	if n := count(t, db, `SELECT count(*) FROM price_point WHERE price_cents <= 0`); n != 0 {
		t.Errorf("%d price points at zero", n)
	}
}

func TestCarryForward(t *testing.T) {
	db := openDB(t)
	snap := scorcher(t, db)
	mustRecord(t, db, snap, day1)
	st := mustRecord(t, db, withQuote(snap, Quote{ID: 845712, TrendFoil: f(0.30), LowFoil: f(0.05)}), day2)
	n, ok := pointOf(t, db, "ogn-001", "normal", day2)
	if !ok || n.price != 7 || n.low.Int64 != 2 || n.carried != 1 || n.susp != 0 {
		t.Errorf("normal day 2 = %+v (found %v), want the day-1 price carried", n, ok)
	}
	if fo, _ := pointOf(t, db, "ogn-001", "foil", day2); fo.price != 30 || fo.carried != 0 {
		t.Errorf("foil day 2 = %+v", fo)
	}
	if st.Carried != 1 {
		t.Errorf("Carried = %d, want 1", st.Carried)
	}
	// A fresh quote the same day replaces the carried one.
	mustRecord(t, db, withQuote(snap, Quote{ID: 845712, Trend: f(0.08), Low: f(0.03)}), day2)
	if n, _ := pointOf(t, db, "ogn-001", "normal", day2); n.price != 8 || n.carried != 0 {
		t.Errorf("normal day 2 after a fresh quote = %+v", n)
	}
}

func TestRerunSameDayOverwrites(t *testing.T) {
	db := openDB(t)
	snap := scorcher(t, db)
	mustRecord(t, db, snap, day1)
	mustRecord(t, db, withQuote(snap, Quote{ID: 845712, Trend: f(0.09), Low: f(0.02)}), day1)
	if n := count(t, db, `SELECT count(*) FROM price_point pp JOIN card_finish cf ON cf.id=pp.item_id WHERE pp.item_kind='card' AND cf.finish='normal'`); n != 1 {
		t.Fatalf("%d rows for the normal finish, want 1", n)
	}
	if n, _ := pointOf(t, db, "ogn-001", "normal", day1); n.price != 9 {
		t.Errorf("price = %d, want 9", n.price)
	}
}

func TestSuspectJump(t *testing.T) {
	cases := []struct {
		name          string
		before, after float64
		want          int
	}{
		{"more than doubled", 10.00, 25.00, 1},
		{"more than halved", 25.00, 10.00, 1},
		{"tiny card tripled", 0.02, 0.06, 0},
		{"plain rise", 10.00, 15.00, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := openDB(t)
			snap := scorcher(t, db)
			mustRecord(t, db, withQuote(snap, Quote{ID: 845712, Trend: f(c.before)}), day1)
			st := mustRecord(t, db, withQuote(snap, Quote{ID: 845712, Trend: f(c.after)}), day2)
			p, _ := pointOf(t, db, "ogn-001", "normal", day2)
			if p.susp != c.want || st.Suspect != c.want {
				t.Errorf("suspect = %d (stats %d), want %d", p.susp, st.Suspect, c.want)
			}
		})
	}
}

func TestSealedProductPrice(t *testing.T) {
	db := openDB(t)
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	mustRecord(t, db, snap, day1)
	var price int
	var low sql.NullInt64
	err := db.QueryRow(`SELECT pp.price_cents, pp.low_cents FROM price_point pp JOIN product p ON p.id = pp.item_id
	                    WHERE pp.item_kind='product' AND p.cardmarket_id=845721 AND pp.day=?`, day1).Scan(&price, &low)
	if err != nil {
		t.Fatal(err)
	}
	if price != 15197 || low.Int64 != 6497 {
		t.Errorf("price=%d low=%d, want 15197 6497", price, low.Int64)
	}
}

func TestUnattachedCardHasNoPrice(t *testing.T) {
	db := openDB(t)
	importCards(t, db, card("ogn-001", "Common", 0, "normal", "foil"))
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	st := mustRecord(t, db, snap, day1)
	if n := count(t, db, `SELECT count(*) FROM price_point WHERE item_kind='card'`); n != 0 {
		t.Errorf("%d card price points, want 0", n)
	}
	if st.Unpriced != 2 {
		t.Errorf("Unpriced = %d, want 2 (both finishes of the unattached card)", st.Unpriced)
	}
}

func TestNoCarryForwardOnceUnlinked(t *testing.T) {
	db := openDB(t)
	snap := scorcher(t, db)
	mustRecord(t, db, snap, day1)
	if err := Ignore(ctx, db, 845712); err != nil { // the product was the wrong one for this card
		t.Fatal(err)
	}
	st := mustRecord(t, db, snap, day2)
	if _, ok := pointOf(t, db, "ogn-001", "normal", day2); ok {
		t.Error("an unlinked card must not keep carrying the old product's price")
	}
	if st.Carried != 0 {
		t.Errorf("Carried = %d, want 0", st.Carried)
	}
	if n := count(t, db, `SELECT count(*) FROM card_quote WHERE card_id = (SELECT id FROM card WHERE riftbound_id='ogn-001') AND price_cents IS NOT NULL`); n != 0 {
		t.Errorf("card_quote still prices %d finishes of the unlinked card", n)
	}
}

// The price kept is the one Cardmarket shows as "Tendance des prix": the plain average of the file
// can sit far from every figure of the page (60 for a card sold around 37).
func TestPriceIsTrendNotAverage(t *testing.T) {
	db := openDB(t)
	snap := withQuote(scorcher(t, db), Quote{ID: 845712, Avg: f(9.99), Trend: f(1.50), Low: f(1.00), AvgFoil: f(4.00), TrendFoil: f(0)})
	mustRecord(t, db, snap, day1)
	if n, _ := pointOf(t, db, "ogn-001", "normal", day1); n.price != 150 {
		t.Errorf("normal = %d, want 150 (the trend, not the average)", n.price)
	}
	// No trend: the average stands in rather than losing the reading.
	if fo, ok := pointOf(t, db, "ogn-001", "foil", day1); !ok || fo.price != 400 || fo.carried != 0 {
		t.Errorf("foil = %+v (found %v), want the average 400 as a fresh quote", fo, ok)
	}
}

func TestReadingsAreListedAndOneCanBeForgotten(t *testing.T) {
	db := openDB(t)
	for _, key := range []string{"2026-12-05", "2026-12-05T00:53", "2026-12-05T21:14"} {
		if _, err := db.Exec(`INSERT INTO price_point (item_kind, item_id, source, day, price_cents) VALUES ('card', 1, 'cardmarket', ?, 100), ('card', 2, 'cardmarket', ?, 200)`, key, key); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Readings(ctx, db)
	if err != nil || len(list) != 3 || list[0].Key != "2026-12-05" || list[2].Key != "2026-12-05T21:14" || list[2].Points != 2 {
		t.Fatalf("readings = %+v, %v", list, err)
	}
	// The plain day goes, the two files of that day stay.
	if n, err := Forget(ctx, db, "2026-12-05"); err != nil || n != 2 {
		t.Fatalf("forgot %d points, %v", n, err)
	}
	if list, _ := Readings(ctx, db); len(list) != 2 || list[0].Key != "2026-12-05T00:53" {
		t.Errorf("after forgetting: %+v", list)
	}
	if n, _ := Forget(ctx, db, "2026-01-01"); n != 0 {
		t.Errorf("forgetting a reading that is not there: %d", n)
	}
}
