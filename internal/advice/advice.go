package advice

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Reason is one reason of a piece of advice, said in plain words.
type Reason struct {
	Signal Signal `json:"signal"`
	Text   string `json:"text"`
}

// Advice is a card finish to buy, or to sell, with its reasons.
type Advice struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Set         string   `json:"set"`
	Number      string   `json:"number"`
	Name        string   `json:"name"`
	Finish      string   `json:"finish"`
	Kind        string   `json:"kind"` // buy or sell
	StartedOn   string   `json:"startedOn"`
	Price       int      `json:"price"`     // trend now
	Low         int      `json:"low"`       // cheapest offer now
	Breakeven   int      `json:"breakeven"` // buy: trend at which a resale covers the price paid and the fees
	Reasons     []Reason `json:"reasons"`
	RotatesOn   string   `json:"rotatesOn"`
	Held        int      `json:"held"`        // sell: copies held
	PaidPerCopy int      `json:"paidPerCopy"` // sell: price paid for one copy bought for resale
	NetGain     int      `json:"netGain"`     // sell: per copy, fees taken off
	counted     int      // signals that count toward a buy
}

// item is what the advice knows of one card finish on a day.
type item struct {
	finish, card, set int64
	key, setCode, num string
	name, finishName  string
	rotatesOn         string
	series            []Reading
	stock             int
	resaleBought      int // copies bought for resale, undone lines left out
	resaleHeld        int // of those, still held: bought less sold since, never more than the stock
	paid              int // paid for the copies bought for resale
	target            int // price_watch, 0 when none
	flaggedOn         string
}

func (it item) now() Reading {
	if len(it.series) == 0 {
		return Reading{}
	}
	return it.series[len(it.series)-1]
}

// state loads every linked card finish of the catalogue with what the advice reads of it.
func state(ctx context.Context, db *sql.DB, day string) ([]*item, error) {
	series, err := Series(ctx, db, day, steadyDays+1)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT cf.id, c.id, c.set_id, c.riftbound_id, s.code, c.collector_number, c.name, cf.finish,
		COALESCE(s.rotates_on, ''),
		COALESCE((SELECT SUM(m.qty) FROM movement m WHERE m.card_finish_id = cf.id AND m.moved_on <= ?), 0),
		COALESCE(r.qty, 0), COALESCE(r.paid, 0),
		COALESCE((SELECT -SUM(o.qty) FROM movement o WHERE o.card_finish_id = cf.id AND o.qty < 0 AND o.reverses IS NULL
		          AND NOT EXISTS (SELECT 1 FROM movement u WHERE u.reverses = o.id)
		          AND o.moved_on >= r.first AND o.moved_on <= ?), 0),
		COALESCE((SELECT w.min_cents FROM price_watch w WHERE w.card_id = c.id), 0),
		COALESCE((SELECT f.flagged_on FROM meta_flag f WHERE f.card_id = c.id), '')
		FROM card_finish cf JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id
		LEFT JOIN (SELECT m.card_finish_id AS id, SUM(m.qty) AS qty, SUM(p.paid_cents) AS paid, MIN(m.moved_on) AS first
		           FROM movement m JOIN purchase p ON p.kind = 'movement' AND p.ref_id = m.id
		           WHERE p.for_resale = 1 AND NOT EXISTS (SELECT 1 FROM movement u WHERE u.reverses = m.id)
		           GROUP BY m.card_finish_id) r ON r.id = cf.id
		WHERE cf.cardmarket_id IS NOT NULL ORDER BY c.riftbound_id, cf.finish`, day[:10]+"~", day[:10]+"~")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*item
	for rows.Next() {
		it := &item{}
		var sold int
		if err := rows.Scan(&it.finish, &it.card, &it.set, &it.key, &it.setCode, &it.num, &it.name, &it.finishName,
			&it.rotatesOn, &it.stock, &it.resaleBought, &it.paid, &sold, &it.target, &it.flaggedOn); err != nil {
			return nil, err
		}
		it.resaleHeld = max(0, min(it.stock, it.resaleBought-sold))
		it.series = series[it.finish]
		out = append(out, it)
	}
	return out, rows.Err()
}

func daysBetween(from, to string) int {
	a, err1 := time.Parse("2006-01-02", from[:10])
	b, err2 := time.Parse("2006-01-02", to[:10])
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(math.Round(b.Sub(a).Hours() / 24))
}

func monthsBetween(from, to string) int {
	a, _ := time.Parse("2006-01-02", from[:10])
	b, _ := time.Parse("2006-01-02", to[:10])
	m := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.Day() < a.Day() {
		m--
	}
	return m
}

var months = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

func frDay(day string, year bool) string {
	t, err := time.Parse("2006-01-02", day[:10])
	if err != nil {
		return day
	}
	s := fmt.Sprintf("%d %s", t.Day(), months[t.Month()-1])
	if year {
		s += fmt.Sprintf(" %d", t.Year())
	}
	return s
}

func euros(cents int) string {
	return strings.Replace(fmt.Sprintf("%.2f €", float64(cents)/100), ".", ",", 1)
}

func pct(f float64) int { return int(math.Round(f * 100)) }

// buyAdvice is the advice to buy one finish on day, or nil.
func buyAdvice(it *item, siblings []*item, day string, fees Fees) *Advice {
	now := it.now()
	if !buyable(it, day) || len(it.series) == 0 || now.Price < floorCents {
		return nil
	}
	var reasons []Reason
	if tightening(it.series) {
		reasons = append(reasons, Reason{OfferTightening, fmt.Sprintf("L'offre la moins chère remonte depuis %d jours", tightenDays)})
	}
	if steadyRise(it.series) {
		reasons = append(reasons, Reason{SteadyRise, fmt.Sprintf("Hausse régulière de %d %% sur %d jours", pct(risePct(it.series, steadyDays-1)), steadyDays)})
	}
	if risePct(it.series, siblingDays) < selfRiseMax {
		best := 0.0
		for _, s := range siblings {
			best = max(best, risePct(s.series, siblingDays))
		}
		if best >= siblingRiseMin {
			reasons = append(reasons, Reason{FollowsSibling, fmt.Sprintf("Une autre version a pris %d %% en %d jours", pct(best), siblingDays)})
		}
	}
	if it.flaggedOn != "" && daysBetween(it.flaggedOn, day) <= metaDays {
		reasons = append(reasons, Reason{MetaFlag, "Marquée méta le " + frDay(it.flaggedOn, false)})
	}
	if len(reasons) < 2 {
		return nil
	}
	a := it.advice("buy", fees)
	a.counted = len(reasons)
	a.Reasons = append(reasons, Reason{Rotation, fmt.Sprintf("%d mois avant la rotation", monthsBetween(day, it.rotatesOn))})
	return &a
}

// sellAdvice is the advice to sell one finish bought for resale, or nil.
// buyable: a card may be advised to buy at all, whatever its signals; one that no longer is loses its
// advice at once, while one whose signals go keeps it a few days (signals come and go with the noise).
func buyable(it *item, day string) bool {
	return it.rotatesOn != "" && daysBetween(day, it.rotatesOn) >= buyMinDays && it.resaleHeld == 0
}

func sellAdvice(it *item, day string, fees Fees) *Advice {
	if it.resaleHeld <= 0 {
		return nil
	}
	var reasons []Reason
	if it.rotatesOn != "" && daysBetween(day, it.rotatesOn) < sellBeforeDays {
		reasons = append(reasons, Reason{RotationSoon, "Rotation le " + frDay(it.rotatesOn, true) + " : à vendre avant"})
	}
	if fading(it.series) {
		peak := 0
		for _, r := range it.series {
			peak = max(peak, r.Price)
		}
		reasons = append(reasons, Reason{Fading, fmt.Sprintf("La cote a reculé de %d %% depuis son plus haut", pct(1-float64(it.now().Price)/float64(peak)))})
	}
	if it.target > 0 && it.now().Low >= it.target {
		reasons = append(reasons, Reason{TargetReached, "Ton prix de vente (" + euros(it.target) + ") est atteint"})
	}
	if len(reasons) == 0 {
		return nil
	}
	a := it.advice("sell", fees)
	a.Reasons = reasons
	return &a
}

func (it *item) advice(kind string, fees Fees) Advice {
	now := it.now()
	a := Advice{Key: it.key, Set: it.setCode, Number: it.num, Name: it.name, Finish: it.finishName, Kind: kind,
		Price: now.Price, Low: now.Low, RotatesOn: it.rotatesOn}
	low := now.Low
	if low <= 0 {
		low = now.Price
	}
	if kind == "buy" {
		a.Breakeven = fees.Breakeven(low)
	} else {
		a.Held = it.resaleHeld
		if it.resaleBought > 0 {
			a.PaidPerCopy = it.paid / it.resaleBought
		}
		a.NetGain = now.Price*(10000-fees.BasisPoints)/10000 - fees.FixedCents - a.PaidPerCopy
	}
	return a
}

// compute gives the advice of day: the buys, capped and in order, and the sells.
func compute(ctx context.Context, db *sql.DB, day string) (buys, sells []*Advice, byKey map[string]*item, err error) {
	fees, err := LoadFees(ctx, db)
	if err != nil {
		return nil, nil, nil, err
	}
	items, err := state(ctx, db, day)
	if err != nil {
		return nil, nil, nil, err
	}
	versions := map[string][]*item{}
	for _, it := range items {
		k := fmt.Sprintf("%d|%s", it.set, it.name)
		versions[k] = append(versions[k], it)
	}
	byKey = map[string]*item{}
	for _, it := range items {
		byKey[it.key+"|"+it.finishName] = it
		var siblings []*item
		for _, s := range versions[fmt.Sprintf("%d|%s", it.set, it.name)] {
			if s != it {
				siblings = append(siblings, s)
			}
		}
		if a := buyAdvice(it, siblings, day, fees); a != nil {
			buys = append(buys, a)
		}
		if a := sellAdvice(it, day, fees); a != nil {
			sells = append(sells, a)
		}
	}
	sort.SliceStable(buys, func(i, j int) bool {
		if buys[i].counted != buys[j].counted {
			return buys[i].counted > buys[j].counted
		}
		return buys[i].RotatesOn > buys[j].RotatesOn
	})
	if len(buys) > maxBuy {
		buys = buys[:maxBuy]
	}
	return buys, sells, byKey, nil
}

// Run opens, keeps up to date and closes the advice of day, in one transaction, and returns the
// pieces of advice to sell opened today: the ones to tell.
func Run(ctx context.Context, db *sql.DB, day string) ([]Advice, error) {
	buys, sells, byKey, err := compute(ctx, db, day)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	type row struct {
		id, finish int64
		kind       string
		missed     string // first day its signals went, "" while they hold
	}
	open := map[string]row{} // finish id|kind -> open advice
	rows, err := tx.QueryContext(ctx, `SELECT id, card_finish_id, kind, COALESCE(missed_on, '') FROM advice WHERE ended_on IS NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.finish, &r.kind, &r.missed); err != nil {
			rows.Close()
			return nil, err
		}
		open[fmt.Sprintf("%d|%s", r.finish, r.kind)] = r
	}
	rows.Close()
	byFinish := map[int64]*item{}
	for _, it := range byKey {
		byFinish[it.finish] = it
	}
	var opened []Advice
	keep := func(list []*Advice) error {
		for _, a := range list {
			it := byKey[a.Key+"|"+a.Finish]
			reasons, _ := json.Marshal(a.Reasons)
			k := fmt.Sprintf("%d|%s", it.finish, a.Kind)
			if r, ok := open[k]; ok {
				delete(open, k)
				if _, err := tx.ExecContext(ctx, `UPDATE advice SET reasons = ?, missed_on = NULL WHERE id = ?`, string(reasons), r.id); err != nil {
					return err
				}
				continue
			}
			var breakeven any
			if a.Kind == "buy" {
				breakeven = a.Breakeven
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO advice (card_finish_id, kind, started_on, price_cents, low_cents, breakeven_cents, reasons)
				VALUES (?, ?, ?, ?, NULLIF(?, 0), ?, ?)`, it.finish, a.Kind, day[:10], a.Price, a.Low, breakeven, string(reasons)); err != nil {
				return err
			}
			if a.Kind == "sell" && worthTelling(*a) {
				var recent int
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM advice WHERE card_finish_id = ? AND kind = 'sell'
					AND ended_on IS NOT NULL AND ended_on >= date(?, '-30 days')`, it.finish, day[:10]).Scan(&recent); err != nil {
					return err
				}
				if recent == 0 {
					opened = append(opened, *a)
				}
			}
		}
		return nil
	}
	if err := keep(buys); err != nil {
		return nil, err
	}
	if err := keep(sells); err != nil {
		return nil, err
	}
	// The advice no longer given today: closed at once when the card can no longer be advised at all,
	// after graceDays when only its signals went (from the first of those days).
	for _, r := range open {
		it := byFinish[r.finish]
		still := it != nil && ((r.kind == "buy" && buyable(it, day)) || (r.kind == "sell" && it.resaleHeld > 0))
		var err error
		switch {
		case !still:
			_, err = tx.ExecContext(ctx, `UPDATE advice SET ended_on = ? WHERE id = ?`, day[:10], r.id)
		case r.missed == "":
			_, err = tx.ExecContext(ctx, `UPDATE advice SET missed_on = ? WHERE id = ?`, day[:10], r.id)
		case daysBetween(r.missed, day) >= graceDays-1:
			_, err = tx.ExecContext(ctx, `UPDATE advice SET ended_on = missed_on WHERE id = ?`, r.id)
		}
		if err != nil {
			return nil, err
		}
	}
	return opened, tx.Commit()
}

// worthTelling: a notification is sent for a new advice to sell, except when its only reason is the
// price asked being reached, which the existing alert already tells.
func worthTelling(a Advice) bool {
	for _, r := range a.Reasons {
		if r.Signal != TargetReached {
			return true
		}
	}
	return false
}

// Open lists the advice still open, as it reads on day: prices, copies and gains of now.
func Open(ctx context.Context, db *sql.DB, day string) (buy, sell []Advice, err error) {
	fees, err := LoadFees(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	items, err := state(ctx, db, day)
	if err != nil {
		return nil, nil, err
	}
	byFinish := map[int64]*item{}
	for _, it := range items {
		byFinish[it.finish] = it
	}
	rows, err := db.QueryContext(ctx, `SELECT id, card_finish_id, kind, started_on, reasons FROM advice WHERE ended_on IS NULL ORDER BY started_on, id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	buy, sell = []Advice{}, []Advice{}
	for rows.Next() {
		var id, f int64
		var kind, started, reasons string
		if err := rows.Scan(&id, &f, &kind, &started, &reasons); err != nil {
			return nil, nil, err
		}
		it := byFinish[f]
		// Bought or sold since the last run: not shown until the next one closes it.
		if it == nil || (kind == "buy" && it.resaleHeld > 0) || (kind == "sell" && it.resaleHeld == 0) {
			continue
		}
		a := it.advice(kind, fees)
		a.ID, a.StartedOn = id, started
		if err := json.Unmarshal([]byte(reasons), &a.Reasons); err != nil {
			return nil, nil, err
		}
		for _, r := range a.Reasons {
			if r.Signal != Rotation {
				a.counted++
			}
		}
		if kind == "buy" {
			buy = append(buy, a)
		} else {
			sell = append(sell, a)
		}
	}
	sort.SliceStable(buy, func(i, j int) bool {
		if buy[i].counted != buy[j].counted {
			return buy[i].counted > buy[j].counted
		}
		return buy[i].RotatesOn > buy[j].RotatesOn
	})
	return buy, sell, rows.Err()
}
