package api

import (
	"context"
	"database/sql"
	"net/http"

	"riftbound/internal/ledger"
	"riftbound/internal/products"
)

// setPaid records what was paid for an entry of the journal or a sealed product; nil or zero forgets it.
func setPaid(ctx context.Context, db *sql.DB, kind string, id int64, cents *int) error {
	if cents == nil || *cents <= 0 {
		_, err := db.ExecContext(ctx, `DELETE FROM purchase WHERE kind = ? AND ref_id = ?`, kind, id)
		return err
	}
	table := map[string]string{"movement": "movement WHERE qty > 0 AND reverses IS NULL AND", "holding": "product_holding WHERE"}[kind]
	if table == "" {
		return ledger.ErrNotFound
	}
	var found int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` id = ?`, id).Scan(&found); err != nil {
		return err
	}
	if found == 0 {
		return ledger.ErrNotFound
	}
	_, err := db.ExecContext(ctx, `INSERT INTO purchase (kind, ref_id, paid_cents) VALUES (?, ?, ?)
		ON CONFLICT(kind, ref_id) DO UPDATE SET paid_cents = excluded.paid_cents`, kind, id, *cents)
	return err
}

func (s *Server) putPaid(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Cents *int `json:"cents"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, setPaid(r.Context(), s.DB, r.PathValue("kind"), id, in.Cents)
}

// profitLine is one purchase whose price is known, next to what it is worth today.
type profitLine struct {
	Kind       string `json:"kind"` // card, product
	ID         int64  `json:"id"`
	Key        string `json:"key"` // card key; "" for a product
	Code       string `json:"code"`
	Name       string `json:"name"`
	Detail     string `json:"detail"` // finish and language, or sealed / opened
	Qty        int    `json:"qty"`
	Day        string `json:"day"`
	Origin     string `json:"origin"`
	PaidCents  int    `json:"paidCents"`
	ValueCents *int   `json:"valueCents"` // nil = no quote today
}

type profitJSON struct {
	PaidCents  int          `json:"paidCents"`
	ValueCents int          `json:"valueCents"`
	Unpriced   int          `json:"unpriced"` // purchases without a quote today, counted for zero
	Lines      []profitLine `json:"lines"`
}

// profit compares what was paid with today's quotes, over the purchases whose price was entered.
// A card bought then traded away still counts: the journal does not say which copy left.
func (s *Server) profit(w http.ResponseWriter, r *http.Request) (any, error) {
	out := profitJSON{Lines: []profitLine{}}
	rows, err := s.DB.QueryContext(r.Context(), `
		SELECT m.id, c.riftbound_id, s.code || '-' || c.collector_number, c.name, cf.finish || ' ' || m.lang, m.qty, m.moved_on,
		       COALESCE(m.origin, ''), pu.paid_cents, q.price_cents
		FROM purchase pu
		JOIN movement m ON m.id = pu.ref_id
		JOIN card_finish cf ON cf.id = m.card_finish_id
		JOIN card c ON c.id = cf.card_id
		JOIN card_set s ON s.id = c.set_id
		LEFT JOIN card_quote q ON q.card_finish_id = cf.id
		WHERE pu.kind = 'movement' AND m.qty > 0 AND m.reverses IS NULL
		  AND NOT EXISTS (SELECT 1 FROM movement u WHERE u.reverses = m.id)
		ORDER BY m.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		l := profitLine{Kind: "card"}
		var price sql.NullInt64
		if err := rows.Scan(&l.ID, &l.Key, &l.Code, &l.Name, &l.Detail, &l.Qty, &l.Day, &l.Origin, &l.PaidCents, &price); err != nil {
			return nil, err
		}
		if price.Valid {
			v := l.Qty * int(price.Int64)
			l.ValueCents = &v
		}
		out.Lines = append(out.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Sealed products: worth their own quote while sealed, the cards they held once opened.
	list, err := products.List(r.Context(), s.DB)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		for _, h := range p.Holdings {
			if h.PaidCents == nil {
				continue
			}
			l := profitLine{Kind: "product", ID: h.ID, Name: p.Name, Qty: 1, Day: h.AcquiredOn, Origin: "coffret", PaidCents: *h.PaidCents, Detail: "scellé"}
			switch {
			case h.State == "opened":
				l.Detail = "ouvert"
				if len(p.Contents) > 0 {
					v := p.ContentsCents
					l.ValueCents = &v
				}
			case p.PriceCents != nil:
				l.ValueCents = p.PriceCents
			default:
				l.ValueCents = p.ManualCents
			}
			out.Lines = append(out.Lines, l)
		}
	}
	for _, l := range out.Lines {
		out.PaidCents += l.PaidCents
		if l.ValueCents == nil {
			out.Unpriced++
			continue
		}
		out.ValueCents += *l.ValueCents
	}
	return out, nil
}
