package valuation

import (
	"context"
	"testing"

	"riftbound/internal/ledger"
	"riftbound/internal/testdb"
)

var ctx = context.Background()

const d1, d2, d3 = testdb.Day1, testdb.Day2, testdb.Day3

func point(t *testing.T, pts []Point, day string) Point {
	t.Helper()
	for _, p := range pts {
		if p.Day == day {
			return p
		}
	}
	t.Fatalf("no snapshot for %s in %+v", day, pts)
	return Point{}
}

func TestMarketAndFlowAreSeparated(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", d1, 100, 80)
	testdb.Price(t, db, "tst-009", "foil", d1, 1000, 900)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2}, d1)
	if err := Snapshot(ctx, db, d1); err != nil {
		t.Fatal(err)
	}
	// Day 2: the price of tst-001 rises by 50, and one tst-009 comes in.
	testdb.Price(t, db, "tst-001", "normal", d2, 150, 120)
	testdb.Price(t, db, "tst-009", "foil", d2, 1100, 900)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-009", Qty: 1}, d2)
	if err := Snapshot(ctx, db, d2); err != nil {
		t.Fatal(err)
	}
	h, err := History(ctx, db, "all", 0)
	if err != nil {
		t.Fatal(err)
	}
	p1, p2 := point(t, h, d1), point(t, h, d2)
	if p1.Owned != 200 || p1.Market != 0 || p1.Flow != 200 || p1.Count != 2 {
		t.Errorf("day 1 = %+v, want owned 200, all of it flow", p1)
	}
	// The card that came in on day 2 is flow at its price of the day before (1000); its move of the
	// day (+100) is market, with the +100 of the two cards already there.
	if p2.Owned != 1400 || p2.Market != 200 || p2.Flow != 1000 || p2.Count != 3 {
		t.Errorf("day 2 = %+v, want owned 1400 = 200 + market 200 + flow 1000", p2)
	}
	// Replaying a day overwrites it.
	Snapshot(ctx, db, d2)
	if n := testdb.Int(t, db, `SELECT count(*) FROM portfolio_snapshot WHERE scope='all'`); n != 2 {
		t.Errorf("%d global snapshots, want 2", n)
	}
}

func TestDayWithoutPricesKeepsLastKnown(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", d1, 100, 80)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 1}, d1)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-002", Qty: 1}, d1) // never quoted: worth 0, no error
	Snapshot(ctx, db, d1)
	if err := Snapshot(ctx, db, d2); err != nil {
		t.Fatal(err)
	}
	h, _ := History(ctx, db, "all", 0)
	if p := point(t, h, d2); p.Owned != 100 || p.Market != 0 || p.Flow != 0 {
		t.Errorf("day 2 = %+v, want the value of day 1 and no effect", p)
	}
}

func TestSetScope(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	for n, key := range []string{"tst-001", "tst-002", "tst-009"} {
		finish := "normal"
		if key == "tst-009" {
			finish = "foil"
		}
		testdb.Price(t, db, key, finish, d1, 100*(n+1), 90*(n+1))
	}
	testdb.Price(t, db, "tst-001", "foil", d1, 5000, 4000) // not the reference finish
	testdb.Price(t, db, "prm-001", "foil", d1, 700, 700)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Finish: "foil", Qty: 1}, d1)
	ledger.Add(ctx, db, ledger.Input{Key: "prm-001", Qty: 1}, d1)
	Snapshot(ctx, db, d1)
	h, err := History(ctx, db, "TST", 0)
	if err != nil || len(h) != 1 {
		t.Fatalf("%+v %v", h, err)
	}
	p := h[0]
	// Full set = reference finishes 100+200+300. Remaining = lows of the two missing ones. Owned = the foil copy.
	if p.Fullset != 600 || p.Remaining != 180+270 || p.Owned != 5000 || p.Count != 1 {
		t.Errorf("TST = %+v", p)
	}
	all, _ := History(ctx, db, "all", 0)
	if all[0].Owned != 5700 || all[0].Fullset != 600 {
		t.Errorf("all = %+v", all[0])
	}
}

func TestSealedProductCountsOnceUntilOpened(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name, cardmarket_id) VALUES (1, 'Box', 555)`)
	db.Exec(`INSERT INTO price_point (item_kind, item_id, source, day, price_cents) VALUES ('product', 1, 'cardmarket', ?, 15000)`, d1)
	db.Exec(`INSERT INTO product_holding (product_id, state, acquired_on) VALUES (1, 'sealed', ?)`, d1)
	db.Exec(`INSERT INTO product_holding (product_id, state, acquired_on, opened_on) VALUES (1, 'opened', ?, ?)`, d1, d2)
	Snapshot(ctx, db, d1)
	Snapshot(ctx, db, d2)
	h, _ := History(ctx, db, "all", 0)
	if p := point(t, h, d1); p.Owned != 30000 {
		t.Errorf("day 1 owned = %d, want two sealed boxes", p.Owned)
	}
	if p := point(t, h, d2); p.Owned != 15000 || p.Flow != -15000 {
		t.Errorf("day 2 = %+v, want one sealed box left", p)
	}
}

func TestSummary(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", d1, 100, 80)
	testdb.Price(t, db, "tst-002", "normal", d1, 500, 400)
	testdb.Price(t, db, "tst-003", "normal", d1, 300, 300)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2, Lang: "FR"}, d1)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-002", Qty: 1}, d1)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-004", Qty: 1}, d1) // no quote
	Snapshot(ctx, db, d1)
	testdb.Price(t, db, "tst-001", "normal", d2, 160, 80)  // +60 each, two copies
	testdb.Price(t, db, "tst-002", "normal", d2, 420, 400) // -80
	testdb.Price(t, db, "tst-003", "normal", d2, 900, 300) // not owned: not a mover
	s, err := Summarize(ctx, db, d2)
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalCents != 740 || s.Market1 != 40 || s.Flow1 != 0 || s.PriceDay != d2 || s.Unpriced != 1 || s.NonEnglishCents != 320 {
		t.Errorf("summary = %+v", s)
	}
	if len(s.Up) != 1 || s.Up[0].Key != "tst-001" || s.Up[0].Delta != 120 || s.Up[0].Qty != 2 || s.Up[0].Prev != 100 {
		t.Errorf("up = %+v", s.Up)
	}
	if len(s.Down) != 1 || s.Down[0].Key != "tst-002" || s.Down[0].Delta != -80 {
		t.Errorf("down = %+v", s.Down)
	}
	if s.Pct1 < 0.057 || s.Pct1 > 0.058 { // 40 / 700
		t.Errorf("Pct1 = %v", s.Pct1)
	}
}

func TestSummaryMoversOverThirtyDays(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 100, 80)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day1, 500, 400)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2}, testdb.Day1)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-002", Qty: 1}, testdb.Day1)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day2, 160, 80)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day2, 300, 300)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 130, 80)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day3, 300, 300)
	s, err := Summarize(ctx, db, testdb.Day3)
	if err != nil {
		t.Fatal(err)
	}
	// The history is three days old: the comparison starts at the first reading.
	if s.Since30 != testdb.Day1 {
		t.Errorf("Since30 = %q", s.Since30)
	}
	if len(s.Up30) != 1 || s.Up30[0].Key != "tst-001" || s.Up30[0].Delta != 60 || s.Up30[0].Prev != 100 {
		t.Errorf("up30 = %+v", s.Up30)
	}
	if len(s.Down30) != 1 || s.Down30[0].Key != "tst-002" || s.Down30[0].Delta != -200 {
		t.Errorf("down30 = %+v", s.Down30)
	}
	if len(s.Down) != 1 || s.Down[0].Key != "tst-001" || s.Down[0].Delta != -60 {
		t.Errorf("the day's movers must not change: %+v", s.Down)
	}
}

// Cardmarket sometimes publishes twice a day: each file is a reading of its own. The value of the day
// is at the last file; the movers and the change of the total both compare it with the close of the
// day before, so the two always tell the same story.
func TestTwoFilesTheSameDayAreTwoReadings(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2}, d1)
	testdb.Price(t, db, "tst-001", "normal", d1, 90, 80) // an older reading, keyed by its day alone
	testdb.Price(t, db, "tst-001", "normal", d2+"T00:53", 100, 80)
	testdb.Price(t, db, "tst-001", "normal", d2+"T21:14", 160, 80)
	s, err := Summarize(ctx, db, d2)
	if err != nil {
		t.Fatal(err)
	}
	if s.PriceDay != d2+"T21:14" || s.TotalCents != 320 {
		t.Errorf("price day %q, total %d", s.PriceDay, s.TotalCents)
	}
	if len(s.Up) != 1 || s.Up[0].Prev != 90 || s.Up[0].Delta != 140 || s.Market1 != 140 {
		t.Errorf("up = %+v, market %d, want both against the day before: +140", s.Up, s.Market1)
	}
	if s.Since30 != d1 {
		t.Errorf("since %q, want the day of the first reading", s.Since30)
	}
	// Seen from the day before, none of the two files exists yet.
	if s, _ := Summarize(ctx, db, d1); s.PriceDay != d1 || s.TotalCents != 180 {
		t.Errorf("the day before: price day %q, total %d", s.PriceDay, s.TotalCents)
	}
}

// On the very first day of prices there is no day before: the day is told from its first file.
func TestFirstDayIsToldFromItsFirstFile(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2}, d2)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-002", Qty: 1}, d2)
	testdb.Price(t, db, "tst-001", "normal", d2+"T00:53", 100, 80)
	testdb.Price(t, db, "tst-002", "normal", d2+"T00:53", 500, 400)
	testdb.Price(t, db, "tst-001", "normal", d2+"T21:14", 160, 80)
	testdb.Price(t, db, "tst-002", "normal", d2+"T21:14", 420, 400)
	s, err := Summarize(ctx, db, d2)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Up) != 1 || s.Up[0].Delta != 120 || len(s.Down) != 1 || s.Down[0].Delta != -80 {
		t.Fatalf("up = %+v, down = %+v", s.Up, s.Down)
	}
	if s.Market1 != 40 || s.Flow1 != 700 || s.TotalCents != 740 {
		t.Errorf("market %d, flow %d, total %d, want +120 - 80 = 40 of market on 700 entered", s.Market1, s.Flow1, s.TotalCents)
	}
	if s.Pct1 < 0.057 || s.Pct1 > 0.058 || s.Pct30 != s.Pct1 { // 40 / 700
		t.Errorf("Pct1 = %v, Pct30 = %v, want 40 on the 700 the cards were worth before", s.Pct1, s.Pct30)
	}
}

// The rises page looks at the whole catalogue: a card not owned rises too, and says how many are held.
func TestRisesCoverTheWholeCatalogue(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 100, 80)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day1, 500, 400)
	testdb.Price(t, db, "tst-003", "normal", testdb.Day1, 100, 80)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Qty: 2}, testdb.Day1)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 160, 80)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day3, 900, 800)
	testdb.Price(t, db, "tst-003", "normal", testdb.Day3, 90, 80)
	// First quoted inside the period: compared with its own first reading, so no rise.
	testdb.Price(t, db, "tst-004", "normal", testdb.Day3, 700, 600)

	r, err := RisesOver(ctx, db, testdb.Day3, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Since != testdb.Day1 {
		t.Errorf("Since = %q", r.Since)
	}
	if len(r.List) != 2 || r.List[0].Key != "tst-002" || r.List[0].Delta != 400 || r.List[0].Qty != 0 ||
		r.List[1].Key != "tst-001" || r.List[1].Delta != 60 || r.List[1].Qty != 2 || r.List[1].Prev != 100 {
		t.Errorf("list = %+v", r.List)
	}
	mine, err := RisesOver(ctx, db, testdb.Day3, 7, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine.List) != 1 || mine.List[0].Key != "tst-001" {
		t.Errorf("mine = %+v", mine.List)
	}
}

func TestRisesWithoutReadings(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	r, err := RisesOver(ctx, db, testdb.Day3, 30, false)
	if err != nil || r.Since != "" || r.List == nil || len(r.List) != 0 {
		t.Errorf("r = %+v, err = %v", r, err)
	}
}
