package advice

import "testing"

func TestRecordsAfter30And90(t *testing.T) {
	db := setup(t)
	for _, c := range []struct {
		key   string
		after int
	}{{"tst-001", 1500}, {"tst-002", 1300}} {
		quote := func(day string, cents int) {
			if _, err := db.Exec(`INSERT INTO price_point (item_kind, item_id, source, day, price_cents, low_cents)
				SELECT 'card', cf.id, 'cardmarket', ?, ?, ? FROM card_finish cf JOIN card c ON c.id = cf.card_id
				WHERE c.riftbound_id = ? AND cf.finish = 'normal'`, day, cents, cents, c.key); err != nil {
				t.Fatal(err)
			}
		}
		quote(dayN(0), 1200)
		quote(dayN(29), c.after) // the last reading on or before day 30
		quote(dayN(31), 9999)    // after: not read
		if _, err := db.Exec(`INSERT INTO advice (card_finish_id, kind, started_on, price_cents, low_cents, breakeven_cents, reasons)
			SELECT cf.id, 'buy', ?, 1200, 1190, 1411, '[]' FROM card_finish cf JOIN card c ON c.id = cf.card_id
			WHERE c.riftbound_id = ? AND cf.finish = 'normal'`, dayN(0), c.key); err != nil {
			t.Fatal(err)
		}
	}
	recs, err := Records(ctx, db, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[0].After != 30 || recs[1].After != 90 {
		t.Fatalf("records = %+v", recs)
	}
	r := recs[0]
	if r.Total != 2 || r.Hits != 1 || len(r.List) != 2 {
		t.Fatalf("30 days = %+v", r)
	}
	for _, o := range r.List {
		want := o.Key == "tst-001"
		if o.Hit != want || (o.Key == "tst-001" && o.PriceAfter != 1500) || o.Breakeven != 1411 {
			t.Errorf("%s: %+v", o.Key, o)
		}
	}
	if recs[1].Total != 0 || len(recs[1].List) != 0 {
		t.Errorf("90 days should be empty: %+v", recs[1])
	}
}
