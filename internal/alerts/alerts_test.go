package alerts

import (
	"context"
	"strings"
	"testing"

	"riftbound/internal/ledger"
	"riftbound/internal/testdb"
)

var ctx = context.Background()

func TestDueTellsOncePerFall(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	wish := func(key string, max any) {
		if _, err := db.Exec(`INSERT INTO wish (card_id, qty, max_cents) SELECT id, 1, ? FROM card WHERE riftbound_id = ?`, max, key); err != nil {
			t.Fatal(err)
		}
	}
	wish("tst-001", 150) // two finishes: the cheaper one counts
	wish("tst-009", 500) // too dear for now
	wish("tst-002", nil) // no threshold: never told
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 200, 120)
	testdb.Price(t, db, "tst-001", "foil", testdb.Day1, 900, 800)
	testdb.Price(t, db, "tst-009", "foil", testdb.Day1, 1000, 900)
	testdb.Price(t, db, "tst-002", "normal", testdb.Day1, 1, 1)

	due, err := Due(ctx, db)
	if err != nil || len(due) != 1 || due[0].Key != "tst-001" || due[0].PriceCents != 120 || due[0].MaxCents != 150 || due[0].Finish != "normal" {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if err := Mark(ctx, db, due, testdb.Day1); err != nil {
		t.Fatal(err)
	}
	// Same price the next day: already told.
	testdb.Price(t, db, "tst-001", "normal", testdb.Day2, 200, 120)
	if due, _ := Due(ctx, db); len(due) != 0 {
		t.Errorf("told twice for the same price: %+v", due)
	}
	// Cheaper still: told again.
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 150, 90)
	if due, _ := Due(ctx, db); len(due) != 1 || due[0].PriceCents != 90 {
		t.Errorf("a further fall should be told: %+v", due)
	}
}

func TestDueRearmsWhenThePriceGoesBackUp(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO wish (card_id, qty, max_cents) SELECT id, 1, 150 FROM card WHERE riftbound_id = 'tst-001'`)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 200, 120)
	due, _ := Due(ctx, db)
	Mark(ctx, db, due, testdb.Day1)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day2, 300, 250)
	if due, _ := Due(ctx, db); len(due) != 0 {
		t.Fatalf("above the threshold: %+v", due)
	}
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 200, 130)
	if due, _ := Due(ctx, db); len(due) != 1 || due[0].PriceCents != 130 {
		t.Errorf("a new fall under the threshold should be told, even above the last alert: %+v", due)
	}
}

func TestSummaryFitsANotification(t *testing.T) {
	one := []Alert{{Name: "Seal of Rage", PriceCents: 1901, MaxCents: 2000}}
	if title, body := Summary(one); title != "Seal of Rage sous ton prix" || body != "19,01 € (seuil 20,00 €)" {
		t.Errorf("one: %q / %q", title, body)
	}
	var many []Alert
	for _, n := range []string{"A", "B", "C", "D", "E", "F"} {
		many = append(many, Alert{Name: n, PriceCents: 100, MaxCents: 200})
	}
	title, body := Summary(many)
	if title != "6 cartes sous ton prix" || body != "A 1,00 €, B 1,00 €, C 1,00 €, D 1,00 € et 2 autres" {
		t.Errorf("many: %q / %q", title, body)
	}
}

func TestMessage(t *testing.T) {
	subject, body := Message([]Alert{
		{Key: "ogn-040", Set: "OGN", Number: "040", Name: "Seal of Rage", Finish: "foil", PriceCents: 1901, MaxCents: 2000},
		{Key: "ven-044", Set: "VEN", Number: "044", Name: "Astral Heron", Finish: "normal", PriceCents: 500, MaxCents: 500},
	}, "http://pi:4002")
	if subject != "Hextech Vault : 2 cartes sous ton prix" {
		t.Errorf("subject = %q", subject)
	}
	for _, want := range []string{"OGN-040 Seal of Rage (foil) : 19,01 € (seuil 20,00 €)", "http://pi:4002/wishlist?c=ogn-040", "VEN-044 Astral Heron (non-foil) : 5,00 €"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if subject, _ := Message([]Alert{{Name: "Seal of Rage", Set: "OGN", Number: "040", PriceCents: 1}}, ""); subject != "Hextech Vault : Seal of Rage sous ton prix" {
		t.Errorf("single subject = %q", subject)
	}
}

func TestRaiseKeepsTheAlertUntilSeen(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO wish (card_id, qty, max_cents) SELECT id, 1, 150 FROM card WHERE riftbound_id = 'tst-001'`)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 200, 120)
	state := func() (cents, seen int, on string) {
		t.Helper()
		if err := db.QueryRow(`SELECT COALESCE(alerted_cents, 0), alert_seen, COALESCE(alerted_on, '') FROM wish`).Scan(&cents, &seen, &on); err != nil {
			t.Fatal(err)
		}
		return
	}
	raised, err := Raise(ctx, db, testdb.Day1)
	if err != nil || len(raised) != 1 {
		t.Fatalf("raised = %+v, %v", raised, err)
	}
	if cents, seen, on := state(); cents != 120 || seen != 0 || on != testdb.Day1 {
		t.Fatalf("after the fall: %d seen=%d on %s", cents, seen, on)
	}
	if err := Seen(ctx, db); err != nil {
		t.Fatal(err)
	}
	if raised, _ := Raise(ctx, db, testdb.Day2); len(raised) != 0 {
		t.Errorf("raised twice for the same price: %+v", raised)
	}
	if cents, seen, _ := state(); cents != 120 || seen != 1 {
		t.Errorf("a seen alert stays seen while the price holds: %d seen=%d", cents, seen)
	}
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 150, 90)
	Raise(ctx, db, testdb.Day3)
	if cents, seen, on := state(); cents != 90 || seen != 0 || on != testdb.Day3 {
		t.Errorf("a further fall is news again: %d seen=%d on %s", cents, seen, on)
	}
}

func TestHighTellsOncePerRiseOnOwnedFinishes(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	watch := func(key string, min int) {
		if _, err := db.Exec(`INSERT INTO price_watch (card_id, min_cents) SELECT id, ? FROM card WHERE riftbound_id = ?`, min, key); err != nil {
			t.Fatal(err)
		}
	}
	watch("tst-001", 150)
	watch("tst-002", 150) // not owned: never told
	if _, err := ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Finish: "normal", Qty: 1}, testdb.Day1); err != nil {
		t.Fatal(err)
	}
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 300, 120) // sells 3,00 € on average, offered from 1,20 €: not there yet
	testdb.Price(t, db, "tst-001", "foil", testdb.Day1, 900, 800)   // the foil is not owned: its quote does not count
	testdb.Price(t, db, "tst-002", "normal", testdb.Day1, 999, 900)
	if due, err := RaiseHigh(ctx, db, testdb.Day1); err != nil || len(due) != 0 {
		t.Fatalf("under the price asked: %+v, %v", due, err)
	}
	testdb.Price(t, db, "tst-001", "normal", testdb.Day2, 300, 160)
	due, err := RaiseHigh(ctx, db, testdb.Day2)
	if err != nil || len(due) != 1 || due[0].Key != "tst-001" || due[0].PriceCents != 160 || due[0].MaxCents != 150 || due[0].Finish != "normal" {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if due, _ := RaiseHigh(ctx, db, testdb.Day2); len(due) != 0 {
		t.Errorf("told twice for the same price: %+v", due)
	}
	testdb.Price(t, db, "tst-001", "normal", testdb.Day3, 300, 200)
	if due, _ := RaiseHigh(ctx, db, testdb.Day3); len(due) != 1 || due[0].PriceCents != 200 {
		t.Errorf("a further rise should be told: %+v", due)
	}
	if title, body := SummaryHigh(due); !strings.Contains(title, "au-dessus de ton prix") || !strings.Contains(body, "1,60 €") {
		t.Errorf("summary = %q, %q", title, body)
	}
}

// The threshold is a price to buy at: the lowest offer counts, not the average sale.
func TestDueGoesByTheLowestOffer(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO wish (card_id, qty, max_cents) SELECT id, 1, 150 FROM card WHERE riftbound_id = 'tst-001'`)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day1, 300, 140) // sells 3,00 € on average, offered from 1,40 €
	due, err := Due(ctx, db)
	if err != nil || len(due) != 1 || due[0].PriceCents != 140 || due[0].Finish != "normal" {
		t.Fatalf("due = %+v, %v", due, err)
	}
	Mark(ctx, db, due, testdb.Day1)
	testdb.Price(t, db, "tst-001", "normal", testdb.Day2, 100, 160) // the average falls, the lowest offer goes back up
	if due, _ := Due(ctx, db); len(due) != 0 {
		t.Errorf("no offer under the threshold: %+v", due)
	}
}
