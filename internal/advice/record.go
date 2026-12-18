package advice

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Outcome is what became of one piece of advice to buy, After days later.
type Outcome struct {
	Advice
	After      int  `json:"after"`
	PriceAfter int  `json:"priceAfter"` // trend After days after the advice, 0 when unknown
	Hit        bool `json:"hit"`        // it rose to the breakeven of the day of the advice
}

// Record sums up the advice to buy opened at least After days ago.
type Record struct {
	After int       `json:"after"`
	Total int       `json:"total"`
	Hits  int       `json:"hits"`
	List  []Outcome `json:"list"`
}

// Records tells, 30 and then 90 days after, whether the advice to buy were worth following: the
// price, the breakeven and the advice are those of the day it was given.
func Records(ctx context.Context, db *sql.DB, day string) ([]Record, error) {
	out := []Record{}
	for _, after := range []int{30, 90} {
		r := Record{After: after, List: []Outcome{}}
		t, err := time.Parse("2006-01-02", day[:10])
		if err != nil {
			return nil, err
		}
		before := t.AddDate(0, 0, -after).Format("2006-01-02")
		rows, err := db.QueryContext(ctx, `SELECT a.id, a.started_on, a.reasons, a.price_cents, COALESCE(a.low_cents, 0), COALESCE(a.breakeven_cents, 0),
			c.riftbound_id, s.code, c.collector_number, c.name, cf.finish,
			COALESCE((SELECT p.price_cents FROM price_point p WHERE p.item_kind = 'card' AND p.item_id = a.card_finish_id
			          AND p.source = 'cardmarket' AND p.suspect = 0 AND p.day <= date(a.started_on, '+' || ? || ' days') || '~'
			          ORDER BY p.day DESC LIMIT 1), 0)
			FROM advice a JOIN card_finish cf ON cf.id = a.card_finish_id JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id
			WHERE a.kind = 'buy' AND a.started_on <= ? ORDER BY a.started_on DESC, a.id`, after, before)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			o := Outcome{After: after}
			o.Kind = "buy"
			var reasons string
			if err := rows.Scan(&o.ID, &o.StartedOn, &reasons, &o.Price, &o.Low, &o.Breakeven, &o.Key, &o.Set, &o.Number, &o.Name, &o.Finish, &o.PriceAfter); err != nil {
				rows.Close()
				return nil, err
			}
			o.Reasons = []Reason{}
			json.Unmarshal([]byte(reasons), &o.Reasons)
			o.Hit = o.PriceAfter > 0 && o.PriceAfter >= o.Breakeven
			r.Total++
			if o.Hit {
				r.Hits++
			}
			r.List = append(r.List, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
