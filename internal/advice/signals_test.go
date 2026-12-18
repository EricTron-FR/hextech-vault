package advice

import (
	"fmt"
	"testing"
	"time"

	"riftbound/internal/testdb"
)

// series builds one reading a day from 2026-12-01, trend and cheapest offer given day by day.
func series(prices, lows []int) []Reading {
	start, _ := time.Parse("2006-01-02", "2026-12-01")
	out := make([]Reading, len(prices))
	for i := range prices {
		out[i] = Reading{Date: start.AddDate(0, 0, i).Format("2006-01-02"), Price: prices[i], Low: lows[i]}
	}
	return out
}

func flat(n, v int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// ramp goes from a to b in n steps, evenly.
func ramp(n, a, b int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = a + (b-a)*i/(n-1)
	}
	return out
}

func TestTighteningNeedsSevenDays(t *testing.T) {
	if tightening(series(flat(7, 1000), ramp(7, 800, 950))) {
		t.Error("7 readings are only 6 days back: too short")
	}
}

func TestTighteningSeesOfferRise(t *testing.T) {
	if !tightening(series(flat(8, 1000), ramp(8, 800, 920))) {
		t.Error("cheapest offer from 0.80 to 0.92 of the trend: tightening")
	}
	if tightening(series(flat(8, 1000), ramp(8, 800, 850))) {
		t.Error("0.80 to 0.85: not enough")
	}
}

func TestSteadyRiseRejectsOneDayJump(t *testing.T) {
	jump := append(ramp(29, 1000, 1050), 1200)
	if steadyRise(series(jump, flat(30, 900))) {
		t.Error("+20 % of which +15 % in one day is a jump, not a steady rise")
	}
	if !steadyRise(series(ramp(30, 1000, 1200), flat(30, 900))) {
		t.Error("+20 % evenly over 30 days is a steady rise")
	}
	if steadyRise(series(ramp(29, 1000, 1200), flat(29, 900))) {
		t.Error("29 days: too short")
	}
}

func TestRisePct(t *testing.T) {
	s := series(ramp(20, 1000, 1300), flat(20, 900))
	if p := risePct(s, 14); p < 0.19 || p > 0.21 {
		t.Errorf("risePct over 14 = %.3f, want about 0.20", p)
	}
	if p := risePct(s[:10], 14); p != 0 {
		t.Errorf("too short: %v", p)
	}
}

func TestFadingFromPeak(t *testing.T) {
	prices := append(ramp(10, 1000, 2000), 1900, 1850, 1800)
	lows := append(flat(10, 1800), 1700, 1650, 1600)
	if !fading(series(prices, lows)) {
		t.Error("-10 % from the peak with the cheapest offer falling: fading")
	}
	lows[len(lows)-1] = 1900
	if fading(series(prices, lows)) {
		t.Error("cheapest offer not falling: not fading")
	}
}

func TestSeriesKeepsLastReadingOfADate(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-05T08:00", 100, 90)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-05T20:00", 120, 110)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-06", 130, 115)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-08", 140, 120) // after the day asked
	id := testdb.Int(t, db, `SELECT cf.id FROM card_finish cf JOIN card c ON c.id = cf.card_id WHERE c.riftbound_id = 'tst-001' AND cf.finish = 'normal'`)
	s, err := Series(ctx, db, "2026-12-07", 30)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(s[int64(id)])
	want := fmt.Sprint([]Reading{{Date: "2026-12-05", Price: 120, Low: 110}, {Date: "2026-12-06", Price: 130, Low: 115}})
	if got != want {
		t.Errorf("series = %s, want %s", got, want)
	}
}

func TestSeriesSkipsSuspectReadings(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-05", 100, 90)
	testdb.Price(t, db, "tst-001", "normal", "2026-12-06", 900, 850)
	db.Exec(`UPDATE price_point SET suspect = 1 WHERE day = '2026-12-06'`)
	id := testdb.Int(t, db, `SELECT cf.id FROM card_finish cf JOIN card c ON c.id = cf.card_id WHERE c.riftbound_id = 'tst-001' AND cf.finish = 'normal'`)
	s, _ := Series(ctx, db, "2026-12-07", 30)
	if len(s[int64(id)]) != 1 || s[int64(id)][0].Price != 100 {
		t.Errorf("a suspect reading fed the series: %+v", s[int64(id)])
	}
}
