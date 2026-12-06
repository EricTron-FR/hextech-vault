package products

import (
	"context"
	"errors"
	"strings"
	"testing"

	"riftbound/internal/ledger"
	"riftbound/internal/testdb"
)

var ctx = context.Background()

func TestOpenEntersTheCardsOnce(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name) VALUES (1, 'Box')`)
	testdb.Price(t, db, "tst-009", "foil", testdb.Day1, 1000, 900)
	err := Save(ctx, db, 1, Update{Lang: "ZH", Contents: []ContentInput{{Key: "tst-009", Finish: "foil", Qty: 2}, {Key: "tst-001"}}})
	if err != nil {
		t.Fatal(err)
	}
	id, err := Acquire(ctx, db, 1, testdb.Day1)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := List(ctx, db)
	if len(list) != 1 || list[0].ContentsCents != 2000 || len(list[0].Contents) != 2 || len(list[0].Holdings) != 1 || list[0].Lang != "ZH" {
		t.Fatalf("list = %+v", list)
	}
	if testdb.Owned(t, db, "tst-009") != 0 {
		t.Error("a sealed box does not put its cards in the collection")
	}
	added, err := Open(ctx, db, id, testdb.Day2)
	if err != nil || added != 3 {
		t.Fatalf("added=%d err=%v", added, err)
	}
	if testdb.Owned(t, db, "tst-009") != 2 || testdb.Owned(t, db, "tst-001") != 1 {
		t.Error("cards not entered")
	}
	if n := testdb.Int(t, db, `SELECT count(*) FROM movement WHERE lang='ZH' AND origin='coffret'`); n != 2 {
		t.Errorf("%d lines in the box's language, want 2", n)
	}
	if _, err := Open(ctx, db, id, testdb.Day2); !errors.Is(err, ErrOpened) {
		t.Errorf("second opening: %v", err)
	}
	// Undoing the batch from the journal takes the cards out and seals the box again.
	line := int64(testdb.Int(t, db, `SELECT min(id) FROM movement WHERE batch IS NOT NULL`))
	if _, err := ledger.Undo(ctx, db, line, testdb.Day2); err != nil {
		t.Fatal(err)
	}
	if testdb.Owned(t, db, "tst-009") != 0 || testdb.Int(t, db, `SELECT count(*) FROM product_holding WHERE state='sealed' AND opened_on IS NULL`) != 1 {
		t.Error("undoing the opening should remove the cards and leave the box sealed")
	}
	// A box whose cards are not listed cannot be opened: it would lose its sealed value for nothing.
	db.Exec(`INSERT INTO product (id, name) VALUES (2, 'Empty')`)
	empty, _ := Acquire(ctx, db, 2, testdb.Day1)
	var noCards *ledger.InputError
	if _, err := Open(ctx, db, empty, testdb.Day2); !errors.As(err, &noCards) {
		t.Errorf("opening a box without contents: %v", err)
	}
	if testdb.Int(t, db, `SELECT count(*) FROM product_holding WHERE id=? AND state='sealed'`, empty) != 1 {
		t.Error("the empty box must stay sealed")
	}
	if _, err := Acquire(ctx, db, 99, testdb.Day1); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("unknown product: %v", err)
	}
	var bad *ledger.InputError
	if err := Save(ctx, db, 1, Update{Contents: []ContentInput{{Key: "nope-1"}}}); !errors.As(err, &bad) {
		t.Errorf("unknown card in contents: %v", err)
	}
	if n := testdb.Int(t, db, `SELECT count(*) FROM product_card WHERE product_id=1`); n != 2 {
		t.Errorf("a refused update must leave the contents as they were, got %d lines", n)
	}
}

func TestFillGivesAnEmptyBoxItsKnownCards(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name) VALUES (1, 'Jinx Champion Deck'), (2, 'Jinx Champion Deck (French)'), (3, 'Jinx Trial Deck'), (4, 'Jinx Champion Deck (Chinese)')`)
	Save(ctx, db, 4, Update{Lang: "ZH", Contents: []ContentInput{{Key: "tst-002"}}}) // entered by hand: not touched
	if !Wanting(ctx, db, "Jinx Champion Deck") || Wanting(ctx, db, "Lux Champion Deck") {
		t.Fatal("only a product of that name with nothing inside wants its cards")
	}
	lines := []ContentInput{{Key: "tst-001", Finish: "normal", Qty: 3}, {Key: "tst-009", Finish: "foil", Qty: 1}}
	n, err := Fill(ctx, db, "Jinx Champion Deck", lines)
	if err != nil || n != 2 {
		t.Fatalf("filled %d, %v", n, err)
	}
	count := func(id int) (n int) {
		db.QueryRow(`SELECT COALESCE(SUM(qty),0) FROM product_card WHERE product_id = ?`, id).Scan(&n)
		return
	}
	if count(1) != 4 || count(2) != 4 || count(3) != 0 || count(4) != 1 {
		t.Errorf("cards per product = %d %d %d %d", count(1), count(2), count(3), count(4))
	}
	if Wanting(ctx, db, "Jinx Champion Deck") {
		t.Error("filled once, asked no more")
	}
	// A card the catalogue does not know: the box stays empty, a half list would pass for the whole.
	if n, err := Fill(ctx, db, "Jinx Trial Deck", []ContentInput{{Key: "tst-001", Finish: "normal", Qty: 1}, {Key: "nope-1", Finish: "foil", Qty: 1}}); err == nil || n != 0 || count(3) != 0 {
		t.Errorf("unknown card: filled %d, %v, %d cards", n, err, count(3))
	}
}

func TestFillRaritySetsFromTheBaseCards(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name) VALUES (1, 'Test Set: Common Set'), (2, 'Test Set: Rare Set'), (3, 'Test Set: Full Set'), (4, 'Test Set Booster')`)
	n, err := FillRaritySets(ctx, db)
	if err != nil || n != 3 {
		t.Fatalf("filled %d, %v", n, err)
	}
	var rows []string
	r, _ := db.Query(`SELECT pc.product_id || ':' || count(*) || ':' || group_concat(DISTINCT cf.finish) FROM product_card pc
		JOIN card_finish cf ON cf.id = pc.card_finish_id GROUP BY pc.product_id ORDER BY pc.product_id`)
	defer r.Close()
	for r.Next() {
		var s string
		r.Scan(&s)
		rows = append(rows, s)
	}
	// One copy of each base card, in the finish of the full set; the alternate art is not part of it.
	if got := strings.Join(rows, " "); got != "1:8:normal 2:4:foil 3:12:foil,normal" && got != "1:8:normal 2:4:foil 3:12:normal,foil" {
		t.Errorf("contents = %s", got)
	}
	if n, _ := FillRaritySets(ctx, db); n != 0 {
		t.Errorf("filled twice: %d", n)
	}
}

func TestABoxOpenedLongAgoIsRecordedWithoutItsCards(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name) VALUES (1, 'Booster Box')`) // random cards: nothing listed inside
	id, _ := Acquire(ctx, db, 1, testdb.Day1)
	if err := MarkOpened(ctx, db, id, testdb.Day2); err != nil {
		t.Fatal(err)
	}
	if testdb.Int(t, db, `SELECT count(*) FROM product_holding WHERE id=? AND state='opened' AND opened_on=?`, id, testdb.Day2) != 1 {
		t.Error("the box should be opened on that day")
	}
	if testdb.Int(t, db, `SELECT count(*) FROM movement`) != 0 {
		t.Error("its cards are already in the collection: nothing comes in")
	}
	if err := MarkOpened(ctx, db, id, testdb.Day2); !errors.Is(err, ErrOpened) {
		t.Errorf("opened twice: %v", err)
	}
	// An opened box that brought no card in is simply taken off the list.
	if n, err := Remove(ctx, db, id, testdb.Day2); err != nil || n != 0 {
		t.Fatalf("removed %d cards, %v", n, err)
	}
	if testdb.Int(t, db, `SELECT count(*) FROM product_holding`) != 0 {
		t.Error("the opened box should be gone")
	}
	if _, err := Remove(ctx, db, id, testdb.Day2); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("removing it twice: %v", err)
	}
}

func TestRemovingAnOpenedBoxTakesItsCardsOut(t *testing.T) {
	db := testdb.Open(t)
	testdb.Seed(t, db)
	db.Exec(`INSERT INTO product (id, name) VALUES (1, 'Deck')`)
	Save(ctx, db, 1, Update{Contents: []ContentInput{{Key: "tst-009", Finish: "foil", Qty: 2}, {Key: "tst-001", Finish: "normal", Qty: 1}}})
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Finish: "normal", Qty: 1}, testdb.Day1) // a copy held before the box
	id, _ := Acquire(ctx, db, 1, testdb.Day1)
	if _, err := Open(ctx, db, id, testdb.Day1); err != nil {
		t.Fatal(err)
	}
	n, err := Remove(ctx, db, id, testdb.Day2)
	if err != nil || n != 3 {
		t.Fatalf("removed %d cards, %v", n, err)
	}
	if testdb.Owned(t, db, "tst-009") != 0 || testdb.Owned(t, db, "tst-001") != 1 {
		t.Errorf("only the cards of the box leave: %d, %d", testdb.Owned(t, db, "tst-009"), testdb.Owned(t, db, "tst-001"))
	}
	if testdb.Int(t, db, `SELECT count(*) FROM product_holding`) != 0 {
		t.Error("the box should be gone")
	}
	// Cards of the box that are no longer there (traded since): the box stays, nothing is half done.
	id, _ = Acquire(ctx, db, 1, testdb.Day1)
	Open(ctx, db, id, testdb.Day1)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-009", Finish: "foil", Qty: -2}, testdb.Day2)
	ledger.Add(ctx, db, ledger.Input{Key: "tst-001", Finish: "normal", Qty: -2}, testdb.Day2)
	if _, err := Remove(ctx, db, id, testdb.Day3); !errors.Is(err, ledger.ErrInsufficient) {
		t.Errorf("cards gone since: %v", err)
	}
	if testdb.Int(t, db, `SELECT count(*) FROM product_holding WHERE state = 'opened'`) != 1 {
		t.Error("the box must stay opened when its cards cannot leave")
	}
}

func TestABoxTellsItsCardmarketProduct(t *testing.T) {
	db := testdb.Open(t)
	db.Exec(`INSERT INTO product (id, name, cardmarket_id) VALUES (1, 'Box', 845999), (2, 'Hand made', NULL)`)
	list, err := List(ctx, db)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[0].Market == nil || *list[0].Market != 845999 || list[1].Market != nil {
		t.Errorf("market = %v, %v, want 845999 and none", list[0].Market, list[1].Market)
	}
}
