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
	resaleQty, paid   int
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
		COALESCE((SELECT SUM(m.qty) FROM movement m JOIN purchase p ON p.kind = 'movement' AND p.ref_id = m.id
		          WHERE m.card_finish_id = cf.id AND p.for_resale = 1), 0),
		COALESCE((SELECT SUM(p.paid_cents) FROM movement m JOIN purchase p ON p.kind = 'movement' AND p.ref_id = m.id
		          WHERE m.card_finish_id = cf.id AND p.for_resale = 1), 0),
		COALESCE((SELECT w.min_cents FROM price_watch w WHERE w.card_id = c.id), 0),
		COALESCE((SELECT f.flagged_on FROM meta_flag f WHERE f.card_id = c.id), '')
		FROM card_finish cf JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id
		WHERE cf.cardmarket_id IS NOT NULL ORDER BY c.riftbound_id, cf.finish`, day[:10]+"~")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*item
	for rows.Next() {
		it := &item{}
		if err := rows.Scan(&it.finish, &it.card, &it.set, &it.key, &it.setCode, &it.num, &it.name, &it.finishName,
			&it.rotatesOn, &it.stock, &it.resaleQty, &it.paid, &it.target, &it.flaggedOn); err != nil {
			return nil, err
		}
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
	if len(it.series) == 0 || now.Suspect || now.Price < floorCents || it.rotatesOn == "" ||
		daysBetween(day, it.rotatesOn) < buyMinDays || (it.resaleQty > 0 && it.stock > 0) {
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
func sellAdvice(it *item, day string, fees Fees) *Advice {
	if it.resaleQty <= 0 || it.stock <= 0 {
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
	if it.target > 0 && it.now().Price >= it.target {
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
		a.Held = it.stock
		if it.resaleQty > 0 {
			a.PaidPerCopy = it.paid / it.resaleQty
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
	open := map[string]int64{} // finish id|kind -> advice id
	rows, err := tx.QueryContext(ctx, `SELECT id, card_finish_id, kind FROM advice WHERE ended_on IS NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, f int64
		var kind string
		if err := rows.Scan(&id, &f, &kind); err != nil {
			rows.Close()
			return nil, err
		}
		open[fmt.Sprintf("%d|%s", f, kind)] = id
	}
	rows.Close()
	var opened []Advice
	keep := func(list []*Advice) error {
		for _, a := range list {
			it := byKey[a.Key+"|"+a.Finish]
			reasons, _ := json.Marshal(a.Reasons)
			k := fmt.Sprintf("%d|%s", it.finish, a.Kind)
			if id, ok := open[k]; ok {
				delete(open, k)
				if _, err := tx.ExecContext(ctx, `UPDATE advice SET reasons = ? WHERE id = ?`, string(reasons), id); err != nil {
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
			if a.Kind == "sell" {
				opened = append(opened, *a)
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
	for _, id := range open {
		if _, err := tx.ExecContext(ctx, `UPDATE advice SET ended_on = ? WHERE id = ?`, day[:10], id); err != nil {
			return nil, err
		}
	}
	return opened, tx.Commit()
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
		if it == nil {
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
