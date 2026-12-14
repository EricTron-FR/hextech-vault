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

// setSold records what a removal of the journal brought in, which makes it a sale; nil or zero forgets it.
func setSold(ctx context.Context, db *sql.DB, id int64, cents *int) error {
	if cents == nil || *cents <= 0 {
		_, err := db.ExecContext(ctx, `DELETE FROM sale WHERE movement_id = ?`, id)
		return err
	}
	res, err := db.ExecContext(ctx, `UPDATE movement SET origin = 'vente' WHERE id = ? AND qty < 0 AND reverses IS NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.ErrNotFound
	}
	_, err = db.ExecContext(ctx, `INSERT INTO sale (movement_id, received_cents) VALUES (?, ?)
		ON CONFLICT(movement_id) DO UPDATE SET received_cents = excluded.received_cents`, id, *cents)
	return err
}

func (s *Server) putSold(w http.ResponseWriter, r *http.Request) (any, error) {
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
	return map[string]bool{"ok": true}, setSold(r.Context(), s.DB, id, in.Cents)
}

// profitLine is one purchase whose price is known and whose copies are still held, next to what they are worth today.
type profitLine struct {
	Kind       string `json:"kind"` // card, product
	ID         int64  `json:"id"`
	Key        string `json:"key"` // card key; "" for a product
	Code       string `json:"code"`
	Name       string `json:"name"`
	Detail     string `json:"detail"` // finish and language, or sealed / opened
	Qty        int    `json:"qty"`    // copies still held
	Day        string `json:"day"`
	Origin     string `json:"origin"`
	PaidCents  int    `json:"paidCents"`  // for the copies still held
	ValueCents *int   `json:"valueCents"` // nil = no quote today
}

// saleLine is one sale, next to what the copies sold had cost.
type saleLine struct {
	ID            int64  `json:"id"`
	Key           string `json:"key"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Detail        string `json:"detail"`
	Qty           int    `json:"qty"` // copies sold
	Day           string `json:"day"`
	ReceivedCents int    `json:"receivedCents"`
	CostCents     *int   `json:"costCents"` // nil = some copies sold had no price said
}

type profitJSON struct {
	PaidCents     int          `json:"paidCents"`  // held: paid for
	ValueCents    int          `json:"valueCents"` // held: worth today
	Unpriced      int          `json:"unpriced"`   // purchases without a quote today, counted for zero
	Lines         []profitLine `json:"lines"`
	ReceivedCents int          `json:"receivedCents"` // sold: brought in, over the sales whose cost is known
	SoldCostCents int          `json:"soldCostCents"` // sold: what those copies had cost
	UnknownSales  int          `json:"unknownSales"`  // sales whose cost is not known, left out of the two above
	Sales         []saleLine   `json:"sales"`
}

// profit compares what was paid with today's quotes for the copies held, and with what the sales
// brought for the copies sold. The journal does not say which copy left: a sale takes the copies
// whose price was said, oldest first, of the same card and finish.
func (s *Server) profit(w http.ResponseWriter, r *http.Request) (any, error) {
	out := profitJSON{Lines: []profitLine{}, Sales: []saleLine{}}
	type lot struct {
		line      profitLine
		finish    int64
		qty, paid int // as bought
		left      int // copies not sold yet
		price     sql.NullInt64
	}
	var lots []*lot
	rows, err := s.DB.QueryContext(r.Context(), `
		SELECT m.id, m.card_finish_id, c.riftbound_id, s.code || '-' || c.collector_number, c.name, cf.finish || ' ' || m.lang, m.qty, m.moved_on,
		       COALESCE(m.origin, ''), pu.paid_cents, q.price_cents
		FROM purchase pu
		JOIN movement m ON m.id = pu.ref_id
		JOIN card_finish cf ON cf.id = m.card_finish_id
		JOIN card c ON c.id = cf.card_id
		JOIN card_set s ON s.id = c.set_id
		LEFT JOIN card_quote q ON q.card_finish_id = cf.id
		WHERE pu.kind = 'movement' AND m.qty > 0 AND m.reverses IS NULL
		  AND NOT EXISTS (SELECT 1 FROM movement u WHERE u.reverses = m.id)
		ORDER BY m.moved_on, m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		l := &lot{line: profitLine{Kind: "card"}}
		if err := rows.Scan(&l.line.ID, &l.finish, &l.line.Key, &l.line.Code, &l.line.Name, &l.line.Detail, &l.qty, &l.line.Day, &l.line.Origin, &l.paid, &l.price); err != nil {
			return nil, err
		}
		l.left = l.qty
		lots = append(lots, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	rows, err = s.DB.QueryContext(r.Context(), `
		SELECT m.id, m.card_finish_id, c.riftbound_id, s.code || '-' || c.collector_number, c.name, cf.finish || ' ' || m.lang, -m.qty, m.moved_on, sa.received_cents
		FROM sale sa
		JOIN movement m ON m.id = sa.movement_id
		JOIN card_finish cf ON cf.id = m.card_finish_id
		JOIN card c ON c.id = cf.card_id
		JOIN card_set s ON s.id = c.set_id
		WHERE m.reverses IS NULL AND NOT EXISTS (SELECT 1 FROM movement u WHERE u.reverses = m.id)
		ORDER BY m.moved_on, m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sl saleLine
		var finish int64
		if err := rows.Scan(&sl.ID, &finish, &sl.Key, &sl.Code, &sl.Name, &sl.Detail, &sl.Qty, &sl.Day, &sl.ReceivedCents); err != nil {
			return nil, err
		}
		cost, need := 0, sl.Qty
		for _, l := range lots {
			if need == 0 {
				break
			}
			if l.finish != finish || l.left == 0 {
				continue
			}
			n := min(need, l.left)
			// The share of the line's price: what is left of it goes with the last copies.
			cost += share(l.paid, l.qty, l.left) - share(l.paid, l.qty, l.left-n)
			l.left -= n
			need -= n
		}
		if need == 0 {
			sl.CostCents = &cost
			out.ReceivedCents += sl.ReceivedCents
			out.SoldCostCents += cost
		} else {
			out.UnknownSales++
		}
		out.Sales = append(out.Sales, sl)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// Newest first, as the journal shows them.
	for i, j := 0, len(out.Sales)-1; i < j; i, j = i+1, j-1 {
		out.Sales[i], out.Sales[j] = out.Sales[j], out.Sales[i]
	}
	for i := len(lots) - 1; i >= 0; i-- {
		l := lots[i]
		if l.left == 0 {
			continue
		}
		l.line.Qty, l.line.PaidCents = l.left, share(l.paid, l.qty, l.left)
		if l.price.Valid {
			v := l.left * int(l.price.Int64)
			l.line.ValueCents = &v
		}
		out.Lines = append(out.Lines, l.line)
	}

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

// share is what n copies of a line of qty copies bought for paid cost, rounded so that the shares add up.
func share(paid, qty, n int) int {
	if qty <= 0 {
		return 0
	}
	return paid * n / qty
}
