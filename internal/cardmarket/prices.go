package cardmarket

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

const (
	source = "cardmarket"

	// A fresh quote is flagged suspect when it more than doubles or more than
	// halves since the previous one AND moves by more than this many cents.
	suspectRatio    = 2.0
	suspectMinCents = 200
)

// PriceStats sums up one RecordPrices call.
type PriceStats struct {
	Fresh    int // quotes read from today's file
	Carried  int // no quote today: last known price carried forward
	Suspect  int // fresh quotes flagged as a one-day jump
	Unpriced int // card finishes and sealed products with no price today: never quoted, or attached to no product
}

type item struct {
	kind       string // card (id = card_finish.id) or product
	id         int64
	linked     bool // still attached to a Cardmarket product
	price, low *float64
}

// RecordPrices writes one reading: the price point of every card finish and sealed product,
// under the key given (the minute the file was published, or a plain day). Calling it again
// with the same key overwrites that reading.
func RecordPrices(ctx context.Context, db *sql.DB, snap *Snapshot, day string) (PriceStats, error) {
	var st PriceStats
	if snap == nil || len(snap.Quotes) == 0 {
		return st, errors.New("cardmarket: relevé sans prix")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return st, err
	}
	defer tx.Rollback()

	items, err := loadItems(ctx, tx, snap)
	if err != nil {
		return st, err
	}
	for _, it := range items {
		prevPrice, prevLow, hasPrev, err := previous(ctx, tx, it, day)
		if err != nil {
			return st, err
		}
		switch {
		case it.price != nil && cents(*it.price) > 0:
			price := cents(*it.price)
			var low sql.NullInt64
			if it.low != nil && cents(*it.low) > 0 {
				low = sql.NullInt64{Int64: cents(*it.low), Valid: true}
			}
			suspect := hasPrev && isSuspect(prevPrice, price)
			if err := upsert(ctx, tx, it, day, price, low, false, suspect); err != nil {
				return st, err
			}
			st.Fresh++
			if suspect {
				st.Suspect++
			}
		case hasPrev && it.linked:
			if err := upsert(ctx, tx, it, day, prevPrice, prevLow, true, false); err != nil {
				return st, err
			}
			st.Carried++
		default:
			st.Unpriced++
		}
	}
	return st, tx.Commit()
}

func loadItems(ctx context.Context, tx *sql.Tx, snap *Snapshot) ([]item, error) {
	var items []item
	rows, err := tx.QueryContext(ctx, `SELECT id, finish, cardmarket_id FROM card_finish ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var finish string
		var cm sql.NullInt64
		if err := rows.Scan(&id, &finish, &cm); err != nil {
			rows.Close()
			return nil, err
		}
		it := item{kind: "card", id: id, linked: cm.Valid}
		if q, ok := snap.Quotes[int(cm.Int64)]; ok && cm.Valid {
			if finish == "foil" {
				it.price, it.low = quoted(q.AvgFoil, q.TrendFoil), q.LowFoil
			} else {
				it.price, it.low = quoted(q.Avg, q.Trend), q.Low
			}
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.QueryContext(ctx, `SELECT id, cardmarket_id FROM product WHERE cardmarket_id IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var cm int
		if err := rows.Scan(&id, &cm); err != nil {
			return nil, err
		}
		it := item{kind: "product", id: id, linked: true}
		if q, ok := snap.Quotes[cm]; ok {
			it.price, it.low = quoted(q.Avg, q.Trend), q.Low
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// previous returns the latest price point strictly before day.
func previous(ctx context.Context, tx *sql.Tx, it item, day string) (price int64, low sql.NullInt64, ok bool, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT price_cents, low_cents FROM price_point
		WHERE item_kind = ? AND item_id = ? AND source = ? AND day < ?
		ORDER BY day DESC LIMIT 1`, it.kind, it.id, source, day).Scan(&price, &low)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, low, false, nil
	}
	return price, low, err == nil, err
}

func upsert(ctx context.Context, tx *sql.Tx, it item, day string, price int64, low sql.NullInt64, carried, suspect bool) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO price_point (item_kind, item_id, source, day, price_cents, low_cents, currency, carried, suspect)
		VALUES (?, ?, ?, ?, ?, ?, 'EUR', ?, ?)
		ON CONFLICT(item_kind, item_id, source, day) DO UPDATE SET
		  price_cents = excluded.price_cents, low_cents = excluded.low_cents, currency = excluded.currency,
		  carried = excluded.carried, suspect = excluded.suspect`,
		it.kind, it.id, source, day, price, low, carried, suspect)
	if err != nil {
		return fmt.Errorf("prix %s %d: %w", it.kind, it.id, err)
	}
	return nil
}

// quoted is the price of a reading: the trend, which Cardmarket shows as "Tendance des prix", or
// the average sale price when the file gives no trend, so that the reading is not lost.
func quoted(avg, trend *float64) *float64 {
	if positive(trend) {
		return trend
	}
	return avg
}

func cents(eur float64) int64 { return int64(math.Round(eur * 100)) }

func isSuspect(before, after int64) bool {
	diff := after - before
	if diff < 0 {
		diff = -diff
	}
	if diff <= suspectMinCents || before <= 0 {
		return false
	}
	ratio := float64(after) / float64(before)
	return ratio > suspectRatio || ratio < 1/suspectRatio
}

// Reading is one file of prices kept in the base.
type Reading struct {
	Key    string // the minute the file was published, or a plain day for the older ones
	Points int
}

// Readings lists the readings kept, oldest first.
func Readings(ctx context.Context, db *sql.DB) ([]Reading, error) {
	rows, err := db.QueryContext(ctx, `SELECT day, count(*) FROM price_point WHERE source = ? GROUP BY day ORDER BY day`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reading
	for rows.Next() {
		var r Reading
		if err := rows.Scan(&r.Key, &r.Points); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Forget removes one reading, by its exact key, and returns how many price points went.
func Forget(ctx context.Context, db *sql.DB, key string) (int, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM price_point WHERE source = ? AND day = ?`, source, key)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
