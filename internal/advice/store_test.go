package advice

import (
	"context"
	"testing"

	"riftbound/internal/catalogue"
	"riftbound/internal/testdb"
)

var ctx = context.Background()

func TestDefaultRotations(t *testing.T) {
	db := testdb.Open(t)
	sets := []catalogue.Set{{Code: "OGN", Name: "Origins"}, {Code: "LGC", Name: "Legacy"}, {Code: "KDA", Name: "K/DA"}}
	if _, err := catalogue.Import(ctx, db, sets, nil, testdb.Day1); err != nil {
		t.Fatal(err)
	}
	if err := DefaultRotations(ctx, db); err != nil {
		t.Fatal(err)
	}
	get := func(code string) any {
		var v any
		if err := db.QueryRow(`SELECT rotates_on FROM card_set WHERE code = ?`, code).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if get("OGN") != "2028-01-01" || get("LGC") != "2029-01-01" || get("KDA") != nil {
		t.Fatalf("OGN=%v LGC=%v KDA=%v", get("OGN"), get("LGC"), get("KDA"))
	}
	db.Exec(`UPDATE card_set SET rotates_on = '2028-03-01' WHERE code = 'OGN'`)
	if err := DefaultRotations(ctx, db); err != nil {
		t.Fatal(err)
	}
	if get("OGN") != "2028-03-01" {
		t.Fatalf("a date entered by hand was overwritten: %v", get("OGN"))
	}
}

func TestFeesDefaultsAndBreakeven(t *testing.T) {
	db := testdb.Open(t)
	f, err := LoadFees(ctx, db)
	if err != nil || f != (Fees{BasisPoints: 500, FixedCents: 150}) {
		t.Fatalf("defaults = %+v, %v", f, err)
	}
	if b := f.Breakeven(1190); b != 1411 {
		t.Errorf("Breakeven(1190) = %d, want 1411", b)
	}
	if err := SaveFees(ctx, db, Fees{BasisPoints: 800, FixedCents: 0}); err != nil {
		t.Fatal(err)
	}
	if f, _ := LoadFees(ctx, db); f != (Fees{BasisPoints: 800, FixedCents: 0}) {
		t.Errorf("after save = %+v", f)
	}
}

func TestDefaultRotationsKeepAnErasedDay(t *testing.T) {
	db := testdb.Open(t)
	catalogue.Import(ctx, db, []catalogue.Set{{Code: "OGN", Name: "Origins"}}, nil, testdb.Day1)
	db.Exec(`UPDATE card_set SET rotates_on = '' WHERE code = 'OGN'`)
	DefaultRotations(ctx, db)
	var v string
	db.QueryRow(`SELECT rotates_on FROM card_set WHERE code = 'OGN'`).Scan(&v)
	if v != "" {
		t.Errorf("an erased day came back: %q", v)
	}
}
