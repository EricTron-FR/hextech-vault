// Package advice tells which cards to buy to sell them later, and when to sell those bought for that.
package advice

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// rotations are the days the main sets leave Standard, as Riot announced them; Eric corrects them in
// the settings. Side releases (bundles, boxes, promos) have none and are never advised.
var rotations = map[string]string{
	"OGN": "2028-01-01", "SFD": "2028-01-01", "UNL": "2028-01-01", "VEN": "2028-01-01", "RAD": "2028-01-01",
	"LGC": "2029-01-01", "REC": "2029-01-01",
}

// DefaultRotations gives the known rotation day to the sets that have none yet; a day entered by
// hand is never touched.
func DefaultRotations(ctx context.Context, db *sql.DB) error {
	for code, day := range rotations {
		if _, err := db.ExecContext(ctx, `UPDATE card_set SET rotates_on = ? WHERE code = ? AND rotates_on IS NULL`, day, code); err != nil {
			return err
		}
	}
	return nil
}

// Fees are what a sale on Cardmarket costs: a share of the price and a fixed amount (shipping).
type Fees struct {
	BasisPoints int `json:"basisPoints"` // 500 = 5 %
	FixedCents  int `json:"fixedCents"`
}

var defaultFees = Fees{BasisPoints: 500, FixedCents: 150}

const (
	feeShareKey = "advice_fee_bp"
	feeFixedKey = "advice_fee_fixed_cents"
)

// LoadFees reads the fees from the settings, the defaults for those never set.
func LoadFees(ctx context.Context, db *sql.DB) (Fees, error) {
	f := defaultFees
	for key, dst := range map[string]*int{feeShareKey: &f.BasisPoints, feeFixedKey: &f.FixedCents} {
		var v string
		err := db.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return f, err
		}
		if n, err := strconv.Atoi(v); err == nil {
			*dst = n
		}
	}
	return f, nil
}

// SaveFees keeps the fees in the settings.
func SaveFees(ctx context.Context, db *sql.DB, f Fees) error {
	for key, v := range map[string]int{feeShareKey: f.BasisPoints, feeFixedKey: f.FixedCents} {
		if _, err := db.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, strconv.Itoa(v)); err != nil {
			return err
		}
	}
	return nil
}

// Breakeven is the trend at which selling a card bought at lowCents covers its price and the fees.
func (f Fees) Breakeven(lowCents int) int {
	num := (lowCents + f.FixedCents) * 10000
	den := 10000 - f.BasisPoints
	if den <= 0 {
		return 0
	}
	return (num + den - 1) / den
}
