package ledger

import (
	"context"
	"errors"
	"testing"

	"riftbound/internal/testdb"
)

var ctx = context.Background()

const day = testdb.Day1

func TestAddUsesReferenceFinishByDefault(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	m, err := Add(ctx, db, Input{Key: "tst-001", Qty: 2}, day)
	if err != nil {
		t.Fatal(err)
	}
	if m.Finish != "normal" || m.Lang != "EN" || m.Qty != 2 || m.Key != "tst-001" || m.Set != "TST" || m.Number != "001" || m.Day != day {
		t.Errorf("common: %+v", m)
	}
	if m, _ := Add(ctx, db, Input{Key: "tst-009", Qty: 1, Lang: "FR"}, day); m.Finish != "foil" || m.Lang != "FR" {
		t.Errorf("rare: %+v", m)
	}
	if testdb.Owned(t, db, "tst-001") != 2 {
		t.Error("stock not updated")
	}
}

func TestAddRejectsBadInput(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	for name, in := range map[string]Input{
		"unknown card":       {Key: "tst-999", Qty: 1},
		"finish not printed": {Key: "tst-009", Finish: "normal", Qty: 1},
		"zero quantity":      {Key: "tst-001", Qty: 0},
		"unknown language":   {Key: "tst-001", Qty: 1, Lang: "DE"},
	} {
		var bad *InputError
		if _, err := Add(ctx, db, in, day); !errors.As(err, &bad) {
			t.Errorf("%s: err = %v, want an InputError", name, err)
		}
	}
}

func TestStockNeverGoesNegative(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	Add(ctx, db, Input{Key: "tst-001", Qty: 1}, day)
	if _, err := Add(ctx, db, Input{Key: "tst-001", Qty: -2}, day); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("err = %v, want ErrInsufficient", err)
	}
	// One French copy does not cover the removal of an English one.
	if _, err := Add(ctx, db, Input{Key: "tst-001", Qty: -1, Lang: "FR"}, day); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("other language: err = %v, want ErrInsufficient", err)
	}
	if _, err := Add(ctx, db, Input{Key: "tst-001", Qty: -1}, day); err != nil {
		t.Fatal(err)
	}
	if testdb.Owned(t, db, "tst-001") != 0 {
		t.Error("stock should be back to 0")
	}
}

func TestUndoOnlyOnce(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	m, _ := Add(ctx, db, Input{Key: "tst-001", Qty: 3}, day)
	rev, err := Undo(ctx, db, m.ID, testdb.Day2)
	if err != nil || len(rev) != 1 || rev[0].Qty != -3 || rev[0].Day != testdb.Day2 {
		t.Fatalf("undo = %+v, %v", rev, err)
	}
	if _, err := Undo(ctx, db, m.ID, day); !errors.Is(err, ErrAlreadyUndone) {
		t.Errorf("second undo: %v, want ErrAlreadyUndone", err)
	}
	if _, err := Undo(ctx, db, rev[0].ID, day); !errors.Is(err, ErrAlreadyUndone) {
		t.Errorf("undoing an undo: %v, want ErrAlreadyUndone", err)
	}
	if _, err := Undo(ctx, db, 9999, day); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	if testdb.Owned(t, db, "tst-001") != 0 || testdb.Int(t, db, `SELECT count(*) FROM movement`) != 2 {
		t.Error("the journal should hold the entry and its reversal, nothing deleted")
	}
	list, _ := List(ctx, db, 10, "")
	if len(list) != 2 || !list[1].Undone || list[0].Reverses == nil {
		t.Errorf("list = %+v", list)
	}
}

func TestUndoRefusedWhenCopiesAreGone(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	m, _ := Add(ctx, db, Input{Key: "tst-001", Qty: 2}, day)
	Add(ctx, db, Input{Key: "tst-001", Qty: -2}, day)
	if _, err := Undo(ctx, db, m.ID, day); !errors.Is(err, ErrInsufficient) {
		t.Errorf("err = %v, want ErrInsufficient", err)
	}
}

func TestFillSet(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	Add(ctx, db, Input{Key: "tst-003", Finish: "foil", Qty: 1}, day) // already owned, in another finish
	added, batch, err := FillSet(ctx, db, "tst", "FR", day)
	if err != nil || added != 11 || batch == "" {
		t.Fatalf("added=%d batch=%q err=%v, want 11 cards", added, batch, err)
	}
	if n := testdb.Int(t, db, `SELECT count(*) FROM set_overview WHERE code='TST' AND base_owned=12`); n != 1 {
		t.Error("the base set should be complete")
	}
	if testdb.Owned(t, db, "tst-007a") != 0 {
		t.Error("the alternate art is not part of the full set")
	}
	// Commons in normal, rares in foil, all French, origin full-set.
	if n := testdb.Int(t, db, `SELECT count(*) FROM movement m JOIN card_finish cf ON cf.id=m.card_finish_id JOIN card c ON c.id=cf.card_id
		WHERE m.batch=? AND m.lang='FR' AND m.origin='full-set' AND cf.finish=c.base_finish`, batch); n != 11 {
		t.Errorf("%d movements in the reference finish, want 11", n)
	}
	if again, _, err := FillSet(ctx, db, "TST", "FR", day); err != nil || again != 0 {
		t.Errorf("second fill added %d (err %v), want 0", again, err)
	}
	// Undoing any line of the batch undoes the whole batch.
	id := int64(testdb.Int(t, db, `SELECT min(id) FROM movement WHERE batch=?`, batch))
	rev, err := Undo(ctx, db, id, day)
	if err != nil || len(rev) != 11 {
		t.Fatalf("undo batch: %d lines, %v", len(rev), err)
	}
	if testdb.Int(t, db, `SELECT base_owned FROM set_overview WHERE code='TST'`) != 1 {
		t.Error("only the card owned before the fill should remain")
	}
	if _, _, err := FillSet(ctx, db, "PRM", "EN", day); err == nil {
		t.Error("an annex set has no numbered full set to fill")
	}
	if _, _, err := FillSet(ctx, db, "NOPE", "EN", day); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown set: %v", err)
	}
}

func TestParseQuick(t *testing.T) {
	cases := map[string]Quick{
		"ven 27":                      {Set: "VEN", Number: "027", Qty: 1},
		"VEN-027":                     {Set: "VEN", Number: "027", Qty: 1},
		"ogn 7a f":                    {Set: "OGN", Number: "007a", Finish: "foil", Qty: 1},
		"ogn 303* foil":               {Set: "OGN", Number: "303*", Finish: "foil", Qty: 1},
		"unl t02 n fr x3":             {Set: "UNL", Number: "t02", Finish: "normal", Lang: "FR", Qty: 3},
		"sfd 12 zh 2":                 {Set: "SFD", Number: "012", Lang: "ZH", Qty: 2},
		"  rad   5   -1 ":             {Set: "RAD", Number: "005", Qty: -1},
		"ven27":                       {Set: "VEN", Number: "027", Qty: 1},
		"ogn 1 x2 f en":               {Set: "OGN", Number: "001", Finish: "foil", Lang: "EN", Qty: 2},
		"ven27 x3":                    {Set: "VEN", Number: "027", Qty: 3},
		"ven27 -1":                    {Set: "VEN", Number: "027", Qty: -1},
		"t1a 3":                       {Set: "T1A", Number: "003", Qty: 1},
		"unl t2":                      {Set: "UNL", Number: "t02", Qty: 1},
		"ogn 7b promo":                {Set: "OGN", Number: "007b", Variant: "-promo", Qty: 1},
		"ogn 7 promo metal deluxe x2": {Set: "OGN", Number: "007", Variant: "-promo-metal-deluxe", Qty: 2},
	}
	for text, want := range cases {
		got, err := ParseQuick(text)
		if err != nil || got != want {
			t.Errorf("%q = %+v, %v; want %+v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "ven", "27", "ven 27 de", "ven 27 x0", "ven 27 f n", "ven 27 wat"} {
		if _, err := ParseQuick(text); err == nil {
			t.Errorf("%q: want an error", text)
		}
	}
}

func TestQuickAdd(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	m, err := QuickAdd(ctx, db, "tst 7 x2", "FR", "booster", day)
	if err != nil || m.Key != "tst-007" || m.Qty != 2 || m.Lang != "FR" || m.Finish != "normal" || m.Origin != "booster" {
		t.Fatalf("%+v, %v", m, err)
	}
	if m, err := QuickAdd(ctx, db, "tst 7a", "EN", "", day); err != nil || m.Key != "tst-007a" {
		t.Errorf("%+v, %v", m, err)
	}
	var bad *InputError
	if _, err := QuickAdd(ctx, db, "xyz 1", "EN", "", day); !errors.As(err, &bad) || bad.Error() == "" {
		t.Errorf("unknown set: %v", err)
	}
	if _, err := QuickAdd(ctx, db, "tst 9 n", "EN", "", day); !errors.As(err, &bad) {
		t.Errorf("finish that does not exist: %v", err)
	}
}
