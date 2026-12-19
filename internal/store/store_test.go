package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenAppliesMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for i := 0; i < 2; i++ {
		db, err := Open(path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		var v int
		if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != 18 {
			t.Fatalf("user_version = %d, want 18", v)
		}
		var n int
		if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('card') WHERE name='base_finish'").Scan(&n); err != nil || n != 1 {
			t.Fatalf("card.base_finish missing (n=%d, err=%v)", n, err)
		}
		// The advice (017) was taken out again (018): nothing of it is left.
		var left int
		db.QueryRow(`SELECT (SELECT count(*) FROM sqlite_master WHERE name IN ('advice','meta_flag'))
			+ (SELECT count(*) FROM pragma_table_info('card_set') WHERE name='rotates_on')
			+ (SELECT count(*) FROM pragma_table_info('purchase') WHERE name='for_resale')`).Scan(&left)
		if left != 0 {
			t.Fatalf("%d pieces of the advice left in the schema", left)
		}
		var fk int
		db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
		if fk != 1 {
			t.Fatalf("foreign_keys = %d, want 1", fk)
		}
		db.Close()
	}
}

func TestSetOverviewUsesBaseFinish(t *testing.T) {
	db := open(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO card_set (id, code, name, base_size) VALUES (1,'TST','Test',2)`)
	exec(`INSERT INTO card (id, riftbound_id, set_id, collector_number, name, rarity, is_base, base_finish) VALUES
	      (1,'tst-001',1,'001','Common','Common',1,'normal'),
	      (2,'tst-002',1,'002','Rare','Rare',1,'foil'),
	      (3,'tst-002a',1,'002a','Alt','Showcase',0,'foil')`)
	exec(`INSERT INTO card_finish (id, card_id, finish, cardmarket_id) VALUES (11,1,'normal',901),(12,1,'foil',901),(22,2,'foil',902),(32,3,'foil',903)`)
	exec(`INSERT INTO price_point (item_kind,item_id,source,day,price_cents,low_cents) VALUES
	      ('card',11,'cardmarket','2026-12-05',10,8),
	      ('card',12,'cardmarket','2026-12-05',500,400),
	      ('card',22,'cardmarket','2026-12-05',300,250),
	      ('card',32,'cardmarket','2026-12-05',9000,8000)`)
	exec(`INSERT INTO movement (card_finish_id, moved_on, qty) VALUES (12,'2026-12-05',1)`)

	var fullset, remaining, owned, baseOwned, extraTotal int
	err := db.QueryRow(`SELECT fullset_cents, remaining_cents, owned_cents, base_owned, extra_total FROM set_overview WHERE code='TST'`).
		Scan(&fullset, &remaining, &owned, &baseOwned, &extraTotal)
	if err != nil {
		t.Fatal(err)
	}
	if fullset != 310 || remaining != 250 || owned != 500 || baseOwned != 1 || extraTotal != 1 {
		t.Fatalf("fullset=%d remaining=%d owned=%d baseOwned=%d extraTotal=%d, want 310 250 500 1 1", fullset, remaining, owned, baseOwned, extraTotal)
	}
}
