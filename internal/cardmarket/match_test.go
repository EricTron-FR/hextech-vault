package cardmarket

import (
	"context"
	"database/sql"
	"testing"
)

var ctx = context.Background()

func ahri(t *testing.T, db *sql.DB) {
	importCards(t, db,
		card("ogn-001", "Common", 845712, "normal", "foil"),
		card("ogn-255", "Rare", 847455, "foil"),
		card("ogn-303", "Showcase", 847507, "foil"),
		card("ogn-303*", "Showcase", 847508, "foil"))
}

func mustMatch(t *testing.T, db *sql.DB, snap *Snapshot, day string) MatchStats {
	t.Helper()
	st, err := Match(ctx, db, snap, day)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMatchFollowsHint(t *testing.T) {
	db := openDB(t)
	ahri(t, db)
	st := mustMatch(t, db, snapshot(t), day1)

	for id, want := range map[int]string{845712: "ogn-001", 847455: "ogn-255", 847507: "ogn-303", 847508: "ogn-303*"} {
		if key, kind := linked(t, db, id); key != want || kind != "auto" {
			t.Errorf("product %d -> %q (%s), want %q (auto)", id, key, kind, want)
		}
	}
	if key, kind := linked(t, db, 907588); key != "" || kind != "" {
		t.Errorf("907588 should stay unattached, got %q (%s)", key, kind)
	}
	// 6 singles: 4 attached; 907588 and 866835 have no card.
	if st.Products != 6 || st.Matched != 4 || st.Unmatched != 2 || st.Conflicts != 0 {
		t.Errorf("stats = %+v", st)
	}
	if n := count(t, db, `SELECT count(*) FROM card_finish cf JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id='ogn-001' AND cf.cardmarket_id=845712`); n != 2 {
		t.Errorf("ogn-001: %d finishes carry the Cardmarket id, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM cardmarket_product WHERE first_seen=? AND last_seen=?`, day1, day1); n != 8 {
		t.Errorf("%d products registered, want 8", n)
	}
}

func TestMatchConflictLeavesBothUnmatched(t *testing.T) {
	db := openDB(t)
	importCards(t, db, card("sfd-095", "Common", 866835, "normal", "foil"), card("sfd-100", "Common", 866835, "normal", "foil"))
	st := mustMatch(t, db, snapshot(t), day1)
	if key, kind := linked(t, db, 866835); key != "" || kind != "" {
		t.Errorf("866835 attached to %q (%s), want nothing", key, kind)
	}
	if st.Conflicts != 1 {
		t.Errorf("Conflicts = %d, want 1", st.Conflicts)
	}
	if n := count(t, db, `SELECT count(*) FROM card_finish WHERE cardmarket_id IS NOT NULL`); n != 0 {
		t.Errorf("%d finishes carry a Cardmarket id, want 0", n)
	}
}

func TestManualSurvivesRematch(t *testing.T) {
	db := openDB(t)
	ahri(t, db)
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	if err := SetManual(ctx, db, 907588, "ogn-255"); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		if key, kind := linked(t, db, 907588); key != "ogn-255" || kind != "manual" {
			t.Errorf("%s: 907588 -> %q (%s), want ogn-255 (manual)", when, key, kind)
		}
		if key, _ := linked(t, db, 847455); key != "" {
			t.Errorf("%s: 847455 still attached to %q", when, key)
		}
		if n := count(t, db, `SELECT cf.cardmarket_id FROM card_finish cf JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id='ogn-255'`); n != 907588 {
			t.Errorf("%s: ogn-255 finish carries %d, want 907588", when, n)
		}
	}
	check("after SetManual")
	mustMatch(t, db, snap, day2)
	check("after rematch")
}

func TestSetManualRejectsUnknown(t *testing.T) {
	db := openDB(t)
	ahri(t, db)
	mustMatch(t, db, snapshot(t), day1)
	if err := SetManual(ctx, db, 907588, "ogn-000"); err == nil {
		t.Error("unknown card: want an error")
	}
	if err := SetManual(ctx, db, 1, "ogn-255"); err == nil {
		t.Error("unknown product: want an error")
	}
	if err := SetManual(ctx, db, 845721, "ogn-255"); err == nil {
		t.Error("sealed product: want an error")
	}
}

func TestIgnore(t *testing.T) {
	db := openDB(t)
	ahri(t, db)
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	if err := Ignore(ctx, db, 847455); err != nil {
		t.Fatal(err)
	}
	st := mustMatch(t, db, snap, day2)
	if key, kind := linked(t, db, 847455); key != "" || kind != "ignored" {
		t.Errorf("847455 -> %q (%s), want ignored", key, kind)
	}
	// 907588 and 866835 are unmatched; the ignored one is not counted.
	if st.Unmatched != 2 || st.Matched != 3 {
		t.Errorf("stats = %+v", st)
	}
	if n := count(t, db, `SELECT count(*) FROM card_finish cf JOIN card c ON c.id=cf.card_id WHERE c.riftbound_id='ogn-255' AND cf.cardmarket_id IS NULL`); n != 1 {
		t.Error("ogn-255 should no longer carry a Cardmarket id")
	}
}

func TestAutoFollowsHintChange(t *testing.T) {
	db := openDB(t)
	ahri(t, db)
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	importCards(t, db, card("ogn-255", "Rare", 907588, "foil"))
	mustMatch(t, db, snap, day2)
	if key, kind := linked(t, db, 907588); key != "ogn-255" || kind != "auto" {
		t.Errorf("907588 -> %q (%s), want ogn-255 (auto)", key, kind)
	}
	if key, kind := linked(t, db, 847455); key != "" || kind != "" {
		t.Errorf("847455 -> %q (%s), want released", key, kind)
	}
}

func TestMatchSealedCreatesProduct(t *testing.T) {
	db := openDB(t)
	snap := snapshot(t)
	mustMatch(t, db, snap, day1)
	mustMatch(t, db, snap, day2)
	if n := count(t, db, `SELECT count(*) FROM product`); n != 2 {
		t.Fatalf("%d products, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM product p JOIN cardmarket_product cp ON cp.product_id = p.id
	                      WHERE p.name='Origins Booster Box' AND p.cardmarket_id=845721 AND cp.id_product=845721 AND cp.match_kind='auto'
	                        AND cp.first_seen=? AND cp.last_seen=?`, day1, day2); n != 1 {
		t.Error("Origins Booster Box not registered as expected")
	}
}

func TestMatchKeepsDataWhenSnapshotInvalid(t *testing.T) {
	db := openDB(t)
	if _, err := Match(ctx, db, &Snapshot{}, day1); err == nil {
		t.Error("empty snapshot: want an error")
	}
}
