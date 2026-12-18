package advice

import (
	"context"
	"database/sql"
	"time"
)

// The thresholds of the signals, in one place: the tests pin them.
const (
	tightenDays    = 7    // the cheapest offer is compared with its share of the trend this many days back
	tightenGain    = 0.10 // ...and must have gained this much of the trend
	steadyDays     = 30   // a steady rise is read over this many days
	steadyRiseMin  = 0.15 // ...must rise at least this much
	siblingDays    = 14   // another version of the card...
	siblingRiseMin = 0.20 // ...rose at least this much
	selfRiseMax    = 0.05 // ...while this one rose less than this
	fadeFromPeak   = 0.90 // the trend fell to this share of its highest
	metaDays       = 60   // a meta flag counts this long
	buyMinDays     = 183  // never buy less than six months before the rotation
	sellBeforeDays = 92   // sell in the last three months before the rotation
	floorCents     = 500  // cards cheaper than this are never advised: the fees eat the gain
	maxBuy         = 20
	graceDays      = 3 // an advice whose signals went closes after this many days without them
)

// Reading is the quote of a card finish on one date: the last reading of that date.
type Reading struct {
	Date    string
	Price   int // trend
	Low     int // cheapest offer, 0 when unknown
	Suspect bool
}

// Signal names one reason to buy or to sell.
type Signal string

const (
	OfferTightening Signal = "offerTightening"
	SteadyRise      Signal = "steadyRise"
	FollowsSibling  Signal = "followsSibling"
	MetaFlag        Signal = "metaFlag"
	Rotation        Signal = "rotation" // time left before the rotation: said, never counted
	RotationSoon    Signal = "rotationSoon"
	Fading          Signal = "fading"
	TargetReached   Signal = "targetReached"
)

// Series reads the Cardmarket quotes of every card finish over the last days up to day included, one
// reading per date (the last one of the date), oldest first.
func Series(ctx context.Context, db *sql.DB, day string, days int) (map[int64][]Reading, error) {
	t, err := time.Parse("2006-01-02", day[:10])
	if err != nil {
		return nil, err
	}
	from := t.AddDate(0, 0, -days).Format("2006-01-02")
	rows, err := db.QueryContext(ctx, `SELECT item_id, day, price_cents, COALESCE(low_cents, 0), suspect
		FROM price_point WHERE item_kind = 'card' AND source = 'cardmarket' AND suspect = 0 AND day > ? AND day <= ?
		ORDER BY item_id, day`, from, day[:10]+"~")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]Reading{}
	for rows.Next() {
		var id int64
		var r Reading
		if err := rows.Scan(&id, &r.Date, &r.Price, &r.Low, &r.Suspect); err != nil {
			return nil, err
		}
		r.Date = r.Date[:10]
		s := out[id]
		if n := len(s); n > 0 && s[n-1].Date == r.Date {
			s[n-1] = r
		} else {
			s = append(s, r)
		}
		out[id] = s
	}
	return out, rows.Err()
}

// tightening: the cheapest offer climbed toward the trend over the last week, sellers being bought out.
func tightening(s []Reading) bool {
	n := len(s)
	if n <= tightenDays {
		return false
	}
	now, then := s[n-1], s[n-1-tightenDays]
	if now.Price <= 0 || then.Price <= 0 || now.Low <= 0 || then.Low <= 0 {
		return false
	}
	return float64(now.Low)/float64(now.Price) >= float64(then.Low)/float64(then.Price)+tightenGain
}

// steadyRise: the trend rose enough over a month, and no single day made half of it.
func steadyRise(s []Reading) bool {
	if len(s) < steadyDays {
		return false
	}
	s = s[len(s)-steadyDays:]
	first, last := s[0].Price, s[len(s)-1].Price
	if first <= 0 || float64(last-first) < steadyRiseMin*float64(first) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if 2*(s[i].Price-s[i-1].Price) > last-first {
			return false
		}
	}
	return true
}

// risePct is how much the trend moved over the last n days, 0 when the series is shorter.
func risePct(s []Reading, n int) float64 {
	if len(s) <= n {
		return 0
	}
	then, now := s[len(s)-1-n].Price, s[len(s)-1].Price
	if then <= 0 {
		return 0
	}
	return float64(now-then) / float64(then)
}

// fading: the trend fell back from its highest and the cheapest offer is coming down.
func fading(s []Reading) bool {
	n := len(s)
	if n <= tightenDays {
		return false
	}
	peak := 0
	for _, r := range s {
		peak = max(peak, r.Price)
	}
	now, then := s[n-1], s[n-1-tightenDays]
	return float64(now.Price) <= fadeFromPeak*float64(peak) && now.Low > 0 && now.Low < then.Low
}
