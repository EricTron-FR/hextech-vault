package advice

import (
	"database/sql"
	"testing"
	"time"

	"riftbound/internal/testdb"
)

// The day of the tests: 31 days of readings, from testdb.Day1 to this one.
const today = "2027-01-04"

func dayN(i int) string {
	t, _ := time.Parse("2006-01-02", testdb.Day1)
	return t.AddDate(0, 0, i).Format("2006-01-02")
}

func setup(t *testing.T) *sql.DB {
	t.Helper()
	db := testdb.Open(t)
	testdb.Seed(t, db)
	if _, err := db.Exec(`UPDATE card_set SET rotates_on = '2028-01-01' WHERE code = 'TST'`); err != nil {
		t.Fatal(err)
	}
	return db
}

// quotes writes one reading a day for 31 days, ending today.
func quotes(t *testing.T, db *sql.DB, key, finish string, prices, lows []int) {
	t.Helper()
	for i := range prices {
		testdb.Price(t, db, key, finish, dayN(i), prices[i], lows[i])
	}
}

// tight: flat trend, the cheapest offer climbing from 0.80 to 0.95 of it over the last week.
func tight(price int) (prices, lows []int) {
	prices = flat(31, price)
	lows = flat(31, price*80/100)
	for i := 24; i < 31; i++ {
		lows[i] = price * (80 + (i-23)*15/7) / 100
	}
	return
}

func flag(t *testing.T, db *sql.DB, key, on string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO meta_flag (card_id, flagged_on) SELECT id, ? FROM card WHERE riftbound_id = ?`, on, key); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, db *sql.DB, day string) []Advice {
	t.Helper()
	sells, err := Run(ctx, db, day)
	if err != nil {
		t.Fatal(err)
	}
	return sells
}

func open(t *testing.T, db *sql.DB) (buy, sell []Advice) {
	t.Helper()
	buy, sell, err := Open(ctx, db, today)
	if err != nil {
		t.Fatal(err)
	}
	return buy, sell
}

func signals(a Advice) []Signal {
	out := []Signal{}
	for _, r := range a.Reasons {
		out = append(out, r.Signal)
	}
	return out
}

func TestBuyNeedsTwoSignals(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("one signal is not enough: %+v", buy)
	}
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	buy, _ := open(t, db)
	if len(buy) != 1 || buy[0].Key != "tst-001" || buy[0].Finish != "normal" {
		t.Fatalf("buy = %+v", buy)
	}
	got := signals(buy[0])
	if len(got) != 3 || got[0] != OfferTightening || got[1] != MetaFlag || got[2] != Rotation {
		t.Errorf("reasons = %v", got)
	}
	if buy[0].Reasons[0].Text != "L'offre la moins chère remonte depuis 7 jours" || buy[0].Reasons[1].Text != "Marquée méta le 20 décembre" {
		t.Errorf("texts = %q, %q", buy[0].Reasons[0].Text, buy[0].Reasons[1].Text)
	}
	if buy[0].Breakeven != (Fees{500, 150}).Breakeven(buy[0].Low) {
		t.Errorf("breakeven = %d for low %d", buy[0].Breakeven, buy[0].Low)
	}
}

func TestMetaFlagExpires(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-11-01") // 64 days before today
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("a flag older than 60 days still counted: %+v", buy)
	}
}

func TestBuyFollowsSibling(t *testing.T) {
	db := setup(t)
	quotes(t, db, "tst-001", "foil", append(flat(17, 2000), ramp(14, 2000, 2500)...), flat(31, 1800))
	quotes(t, db, "tst-001", "normal", flat(31, 1000), flat(31, 900))
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	buy, _ := open(t, db)
	for _, a := range buy {
		if a.Finish == "normal" {
			if signals(a)[0] != FollowsSibling || a.Reasons[0].Text != "Une autre version a pris 25 % en 14 jours" {
				t.Errorf("reasons = %+v", a.Reasons)
			}
			return
		}
	}
	t.Fatalf("the normal finish should follow its foil: %+v", buy)
}

func TestBuyScope(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "prm-001", "foil", p, l)
	flag(t, db, "prm-001", "2026-12-20")
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("a promo without rotation day was advised: %+v", buy)
	}
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-12-20")
	db.Exec(`UPDATE card_set SET rotates_on = '2027-04-14' WHERE code = 'TST'`) // 100 days
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("advised 100 days before the rotation: %+v", buy)
	}
	db.Exec(`UPDATE card_set SET rotates_on = '2028-01-01' WHERE code = 'TST'`)
	p, l = tight(400)
	quotes(t, db, "tst-001", "normal", p, l)
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("advised under the floor: %+v", buy)
	}
}

func TestBuyIsNotDuplicatedAndCloses(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	run(t, db, today)
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice`); n != 1 {
		t.Fatalf("%d advice rows after two runs the same day", n)
	}
	db.Exec(`DELETE FROM meta_flag`)
	for _, d := range []string{"2027-01-05", "2027-01-06", "2027-01-07"} {
		run(t, db, d)
	}
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice WHERE ended_on = '2027-01-05'`); n != 1 {
		t.Fatal("advice not closed once its signals went")
	}
	flag(t, db, "tst-001", "2027-01-08")
	run(t, db, "2027-01-08")
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice WHERE ended_on IS NULL AND started_on = '2027-01-08'`); n != 1 {
		t.Fatal("signals back: a new advice should open")
	}
}

func TestBuyClosesWhenRotationErased(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	db.Exec(`UPDATE card_set SET rotates_on = NULL WHERE code = 'TST'`)
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("still advised without rotation day: %+v", buy)
	}
}

// bought records copies of a finish bought for resale, for paid cents in all.
func bought(t *testing.T, db *sql.DB, key, finish string, qty, paid int) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO movement (card_finish_id, moved_on, qty, origin)
		SELECT cf.id, ?, ?, 'achat' FROM card_finish cf JOIN card c ON c.id = cf.card_id WHERE c.riftbound_id = ? AND cf.finish = ?`,
		testdb.Day1, qty, key, finish)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO purchase (kind, ref_id, paid_cents, for_resale) VALUES ('movement', ?, ?, 1)`, id, paid); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBuyClosesWhenBoughtForResale(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	bought(t, db, "tst-001", "normal", 1, 950)
	run(t, db, today)
	if buy, _ := open(t, db); len(buy) != 0 {
		t.Fatalf("bought for resale, still advised to buy: %+v", buy)
	}
}

func TestSellRotationAndGain(t *testing.T) {
	db := setup(t)
	db.Exec(`UPDATE card_set SET rotates_on = '2027-03-05' WHERE code = 'TST'`) // 60 days
	quotes(t, db, "tst-002", "normal", flat(31, 1600), flat(31, 1500))
	bought(t, db, "tst-002", "normal", 2, 2000)
	sells := run(t, db, today)
	if len(sells) != 1 || sells[0].Key != "tst-002" {
		t.Fatalf("new sells = %+v", sells)
	}
	if again := run(t, db, today); len(again) != 0 {
		t.Fatalf("told twice: %+v", again)
	}
	_, sell := open(t, db)
	if len(sell) != 1 || sell[0].Held != 2 || sell[0].PaidPerCopy != 1000 || sell[0].NetGain != 370 {
		t.Fatalf("sell = %+v", sell)
	}
	if signals(sell[0])[0] != RotationSoon || sell[0].Reasons[0].Text != "Rotation le 5 mars 2027 : à vendre avant" {
		t.Errorf("reasons = %+v", sell[0].Reasons)
	}
}

func TestSellOnTargetAndFading(t *testing.T) {
	db := setup(t)
	prices := append(ramp(24, 1000, 2000), 1950, 1900, 1850, 1800, 1800, 1800, 1800)
	lows := append(flat(24, 1800), 1800, 1750, 1700, 1650, 1600, 1600, 1600)
	quotes(t, db, "tst-003", "normal", prices, lows)
	bought(t, db, "tst-003", "normal", 1, 900)
	db.Exec(`INSERT INTO price_watch (card_id, min_cents) SELECT id, 1500 FROM card WHERE riftbound_id = 'tst-003'`)
	run(t, db, today)
	_, sell := open(t, db)
	if len(sell) != 1 {
		t.Fatalf("sell = %+v", sell)
	}
	got := signals(sell[0])
	if len(got) != 2 || got[0] != Fading || got[1] != TargetReached || sell[0].Reasons[1].Text != "Ton prix de vente (15,00 €) est atteint" {
		t.Errorf("reasons = %+v", sell[0].Reasons)
	}
}

func TestSellClosesWhenSoldOut(t *testing.T) {
	db := setup(t)
	db.Exec(`UPDATE card_set SET rotates_on = '2027-03-05' WHERE code = 'TST'`)
	quotes(t, db, "tst-002", "normal", flat(31, 1600), flat(31, 1500))
	bought(t, db, "tst-002", "normal", 2, 2000)
	run(t, db, today)
	db.Exec(`INSERT INTO movement (card_finish_id, moved_on, qty, origin) SELECT card_finish_id, ?, -2, 'vente' FROM movement`, today)
	run(t, db, today)
	if _, sell := open(t, db); len(sell) != 0 {
		t.Fatalf("sold out, still to sell: %+v", sell)
	}
}

func TestBuyCapAndOrder(t *testing.T) {
	db := setup(t)
	steady := ramp(31, 1000, 1200)
	n := 0
	rows, _ := db.Query(`SELECT c.riftbound_id, cf.finish FROM card_finish cf JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id WHERE s.code = 'TST'`)
	type kf struct{ key, finish string }
	var all []kf
	for rows.Next() {
		var x kf
		rows.Scan(&x.key, &x.finish)
		all = append(all, x)
	}
	rows.Close()
	for _, x := range all {
		p, l := tight(1000)
		if x.key == "tst-012" {
			p = steady
			for i := range l {
				l[i] = p[i] * 80 / 100
			}
			for i := 24; i < 31; i++ {
				l[i] = p[i] * (80 + (i-23)*15/7) / 100
			}
		}
		quotes(t, db, x.key, x.finish, p, l)
		n++
	}
	db.Exec(`INSERT INTO meta_flag (card_id, flagged_on) SELECT id, '2026-12-20' FROM card`)
	run(t, db, today)
	buy, _ := open(t, db)
	if n < 21 || len(buy) != 20 {
		t.Fatalf("%d finishes, %d advised, want 20", n, len(buy))
	}
	if buy[0].Key != "tst-012" {
		t.Errorf("three signals should come first: %s", buy[0].Key)
	}
}

func TestTargetReadsTheCheapestOffer(t *testing.T) {
	db := setup(t)
	quotes(t, db, "tst-004", "normal", flat(31, 1600), flat(31, 1400))
	bought(t, db, "tst-004", "normal", 1, 900)
	db.Exec(`INSERT INTO price_watch (card_id, min_cents) SELECT id, 1500 FROM card WHERE riftbound_id = 'tst-004'`)
	run(t, db, today)
	if _, sell := open(t, db); len(sell) != 0 {
		t.Fatalf("the trend is over the price asked but no offer is: %+v", sell)
	}
}

// own records copies held for play: no price, not for resale.
func own(t *testing.T, db *sql.DB, key, finish string, qty int, on string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO movement (card_finish_id, moved_on, qty, origin)
		SELECT cf.id, ?, ?, 'booster' FROM card_finish cf JOIN card c ON c.id = cf.card_id WHERE c.riftbound_id = ? AND cf.finish = ?`,
		on, qty, key, finish); err != nil {
		t.Fatal(err)
	}
}

func TestSellIgnoresCopiesNotForResale(t *testing.T) {
	db := setup(t)
	db.Exec(`UPDATE card_set SET rotates_on = '2027-03-05' WHERE code = 'TST'`)
	quotes(t, db, "tst-002", "normal", flat(31, 1600), flat(31, 1500))
	own(t, db, "tst-002", "normal", 1, testdb.Day1) // the copy Eric plays
	bought(t, db, "tst-002", "normal", 1, 1000)
	run(t, db, today)
	if _, sell := open(t, db); len(sell) != 1 || sell[0].Held != 1 {
		t.Fatalf("one copy held for resale: %+v", sell)
	}
	own(t, db, "tst-002", "normal", -1, today) // the copy bought for resale, sold
	if _, sell := open(t, db); len(sell) != 0 {
		t.Fatalf("sold, even before the next run, it should leave « À vendre »: %+v", sell)
	}
	run(t, db, today)
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice WHERE kind = 'sell' AND ended_on IS NULL`); n != 0 {
		t.Fatal("the advice to sell should close once the resale copy is sold")
	}
}

func TestUndoneResaleLineDoesNotCount(t *testing.T) {
	db := setup(t)
	db.Exec(`UPDATE card_set SET rotates_on = '2027-03-05' WHERE code = 'TST'`)
	quotes(t, db, "tst-002", "normal", flat(31, 1600), flat(31, 1500))
	own(t, db, "tst-002", "normal", 1, testdb.Day1)
	id := bought(t, db, "tst-002", "normal", 1, 1000)
	db.Exec(`INSERT INTO movement (card_finish_id, moved_on, qty, origin, reverses) SELECT card_finish_id, ?, -1, 'annulation', id FROM movement WHERE id = ?`, today, id)
	run(t, db, today)
	if _, sell := open(t, db); len(sell) != 0 {
		t.Fatalf("an undone purchase is not a copy to sell: %+v", sell)
	}
}

func TestTargetAloneIsNotToldAgain(t *testing.T) {
	db := setup(t)
	quotes(t, db, "tst-004", "normal", flat(31, 1600), flat(31, 1550))
	bought(t, db, "tst-004", "normal", 1, 900)
	db.Exec(`INSERT INTO price_watch (card_id, min_cents) SELECT id, 1500 FROM card WHERE riftbound_id = 'tst-004'`)
	if news := run(t, db, today); len(news) != 0 {
		t.Fatalf("the existing alert already tells a reached price: %+v", news)
	}
	if _, sell := open(t, db); len(sell) != 1 {
		t.Fatal("the page still shows it")
	}
}

func TestSignalsMustFailThreeDaysToClose(t *testing.T) {
	db := setup(t)
	p, l := tight(1000)
	quotes(t, db, "tst-001", "normal", p, l)
	flag(t, db, "tst-001", "2026-12-20")
	run(t, db, today)
	db.Exec(`DELETE FROM meta_flag`)
	run(t, db, "2027-01-05")
	run(t, db, "2027-01-06")
	if buy, _ := open(t, db); len(buy) != 1 {
		t.Fatal("two days without its signals: still open")
	}
	flag(t, db, "tst-001", "2027-01-06")
	run(t, db, "2027-01-07")
	db.Exec(`DELETE FROM meta_flag`)
	run(t, db, "2027-01-08")
	run(t, db, "2027-01-09")
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice WHERE ended_on IS NULL`); n != 1 {
		t.Fatal("signals came back: the count of missed days starts again")
	}
	run(t, db, "2027-01-10")
	if n := testdb.Int(t, db, `SELECT COUNT(*) FROM advice WHERE ended_on = '2027-01-08'`); n != 1 {
		t.Fatal("three days without its signals: closed, from the first of them")
	}
}

func TestNoSecondSellPushWithinThirtyDays(t *testing.T) {
	db := setup(t)
	db.Exec(`UPDATE card_set SET rotates_on = '2027-03-05' WHERE code = 'TST'`)
	quotes(t, db, "tst-002", "normal", flat(31, 1600), flat(31, 1500))
	bought(t, db, "tst-002", "normal", 1, 1000)
	if news := run(t, db, today); len(news) != 1 {
		t.Fatal("first time: told")
	}
	db.Exec(`UPDATE advice SET ended_on = '2027-01-05'`)
	if news := run(t, db, "2027-01-20"); len(news) != 0 {
		t.Fatalf("reopened 15 days after the last one: not told again: %+v", news)
	}
}
