// Package valuation turns the journal and the daily quotes into the value of
// the collection, day by day, and splits each day's change into what prices
// did (market effect) and what came in or went out (flow effect):
//
//	ΔV = Σ q(d-1) × (p(d) − p(d-1))   market
//	   + the rest                      flow
//
// A day without a fresh quote uses the last known one.
package valuation

import (
	"context"
	"database/sql"
	"sort"
	"time"
)

// Point is the value of one scope ("all" or a set code) on one day, in cents.
type Point struct {
	Day       string `json:"day"`
	Owned     int    `json:"owned"`
	Remaining int    `json:"remaining"`
	Fullset   int    `json:"fullset"`
	Market    int    `json:"market"`
	Flow      int    `json:"flow"`
	Count     int    `json:"count"`
}

type quote struct {
	price, low int
	suspect    bool
}

type finish struct {
	id, card int64
	set      string
	isBase   bool // base card, in its reference finish
	manual   sql.NullInt64
	linked   bool
}

// monthAgo returns the day thirty days before day, and the key of the very first reading ("" when there is none).
func monthAgo(ctx context.Context, db *sql.DB, day string) (month, first string, err error) {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "", "", err
	}
	var f sql.NullString
	err = db.QueryRowContext(ctx, `SELECT MIN(day) FROM price_point WHERE item_kind = 'card' AND source = 'cardmarket'`).Scan(&f)
	return t.AddDate(0, 0, -30).Format("2006-01-02"), f.String, err
}

// A reading is keyed by a day ("2026-12-05") or by the minute its file was published
// ("2026-12-05T21:14"). endOf is the bound under which every reading of a day falls; dateOf is
// the day of a reading.
func endOf(day string) string { return day + "~" }

func dateOf(key string) string {
	if len(key) > 10 {
		return key[:10]
	}
	return key
}

// quotesSince returns, for each card finish, its latest quote on or before day, or its first quote when it has none that old.
func quotesSince(ctx context.Context, db *sql.DB, day string) (map[int64]quote, error) {
	rows, err := db.QueryContext(ctx, `SELECT p.item_id, p.price_cents, COALESCE(p.low_cents, p.price_cents), p.suspect
		FROM price_point p
		JOIN (SELECT item_id, COALESCE(MAX(CASE WHEN day <= ? THEN day END), MIN(day)) AS d FROM price_point
		      WHERE item_kind = 'card' AND source = 'cardmarket' GROUP BY item_id) l
		  ON l.item_id = p.item_id AND l.d = p.day
		WHERE p.item_kind = 'card' AND p.source = 'cardmarket'`, endOf(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]quote{}
	for rows.Next() {
		var id int64
		var q quote
		if err := rows.Scan(&id, &q.price, &q.low, &q.suspect); err != nil {
			return nil, err
		}
		out[id] = q
	}
	return out, rows.Err()
}

// moversBetween lists the owned finishes whose quote moved between two readings, the largest
// gains first in up, the largest losses first in down, in euros on the copies held.
func moversBetween(w world, stock map[int64]int, now, prev map[int64]quote, labels map[int64]label) (up, down []Mover) {
	up, down = []Mover{}, []Mover{}
	var movers []Mover
	for _, f := range w.finishes {
		qty := stock[f.id]
		if qty == 0 {
			continue
		}
		q, ok := f.quote(now)
		if !ok {
			continue
		}
		p, okPrev := prev[f.id]
		if !okPrev || !f.linked || q.suspect || p.suspect {
			continue
		}
		if d := qty * (q.price - p.price); d >= moverFloor || d <= -moverFloor {
			l := labels[f.id]
			movers = append(movers, Mover{Key: l.key, Set: l.set, Number: l.number, Name: l.name, Finish: l.finish,
				Qty: qty, Price: q.price, Prev: p.price, Delta: d})
		}
	}
	sort.Slice(movers, func(i, j int) bool { return movers[i].Delta > movers[j].Delta })
	for _, m := range movers {
		if m.Delta > 0 && len(up) < moverCount {
			up = append(up, m)
		}
	}
	for i := len(movers) - 1; i >= 0 && movers[i].Delta < 0 && len(down) < moverCount; i-- {
		down = append(down, movers[i])
	}
	return up, down
}

// Rises is the page of the largest rises: what moved most, per copy, since a day.
type Rises struct {
	Since string  `json:"since"` // day the comparison really starts from, "" without readings
	List  []Mover `json:"list"`  // Delta and Qty: per copy, and the copies held (0 for a card not owned)
}

const riseCount = 60

// RisesOver lists the card finishes of the whole catalogue whose quote rose most, per copy, over the
// last days (0: since the first reading), the largest first; mine keeps only the cards owned.
func RisesOver(ctx context.Context, db *sql.DB, day string, days int, mine bool) (Rises, error) {
	r := Rises{List: []Mover{}}
	_, first, err := monthAgo(ctx, db, day)
	if err != nil || first == "" {
		return r, err
	}
	from := dateOf(first)
	if days > 0 {
		t, _ := time.Parse("2006-01-02", day)
		from = max(from, t.AddDate(0, 0, -days).Format("2006-01-02"))
	}
	w, err := load(ctx, db)
	if err != nil {
		return r, err
	}
	stock, err := stockAt(ctx, db, day)
	if err != nil {
		return r, err
	}
	now, err := quotesAt(ctx, db, "card", day)
	if err != nil {
		return r, err
	}
	old, err := quotesSince(ctx, db, from)
	if err != nil {
		return r, err
	}
	labels, err := labelsOf(ctx, db)
	if err != nil {
		return r, err
	}
	r.Since = from
	for _, f := range w.finishes {
		if mine && stock[f.id] == 0 {
			continue
		}
		q, ok := now[f.id]
		p, okOld := old[f.id]
		if !ok || !okOld || !f.linked || q.suspect || p.suspect {
			continue
		}
		if d := q.price - p.price; d >= moverFloor {
			l := labels[f.id]
			r.List = append(r.List, Mover{Key: l.key, Set: l.set, Number: l.number, Name: l.name, Finish: l.finish,
				Qty: stock[f.id], Price: q.price, Prev: p.price, Delta: d})
		}
	}
	sort.SliceStable(r.List, func(i, j int) bool { return r.List[i].Delta > r.List[j].Delta })
	if len(r.List) > riseCount {
		r.List = r.List[:riseCount]
	}
	return r, nil
}

func prevDay(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

type world struct {
	finishes []finish
	baseOf   map[int64]bool // card id -> is a base card
}

func load(ctx context.Context, db *sql.DB) (world, error) {
	w := world{baseOf: map[int64]bool{}}
	rows, err := db.QueryContext(ctx, `SELECT cf.id, c.id, s.code, c.is_base, c.is_base = 1 AND cf.finish = c.base_finish,
		cf.manual_cents, cf.cardmarket_id IS NOT NULL
		FROM card_finish cf JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id`)
	if err != nil {
		return w, err
	}
	defer rows.Close()
	for rows.Next() {
		var f finish
		var base bool
		if err := rows.Scan(&f.id, &f.card, &f.set, &base, &f.isBase, &f.manual, &f.linked); err != nil {
			return w, err
		}
		if base {
			w.baseOf[f.card] = true
		}
		w.finishes = append(w.finishes, f)
	}
	return w, rows.Err()
}

// quotesAt returns the latest quote of each item on or before day.
func quotesAt(ctx context.Context, db *sql.DB, kind, day string) (map[int64]quote, error) {
	return quotesUpTo(ctx, db, kind, endOf(day))
}

// quotesUpTo returns the latest quote of each item up to a reading, that one included.
func quotesUpTo(ctx context.Context, db *sql.DB, kind, key string) (map[int64]quote, error) {
	rows, err := db.QueryContext(ctx, `SELECT p.item_id, p.price_cents, COALESCE(p.low_cents, p.price_cents), p.suspect
		FROM price_point p
		JOIN (SELECT item_id, MAX(day) AS d FROM price_point
		      WHERE item_kind = ? AND source = 'cardmarket' AND day <= ? GROUP BY item_id) l
		  ON l.item_id = p.item_id AND l.d = p.day
		WHERE p.item_kind = ? AND p.source = 'cardmarket'`, kind, key, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]quote{}
	for rows.Next() {
		var id int64
		var q quote
		if err := rows.Scan(&id, &q.price, &q.low, &q.suspect); err != nil {
			return nil, err
		}
		out[id] = q
	}
	return out, rows.Err()
}

func intMap(ctx context.Context, db *sql.DB, q string, args ...any) (map[int64]int, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func stockAt(ctx context.Context, db *sql.DB, day string) (map[int64]int, error) {
	return intMap(ctx, db, `SELECT card_finish_id, SUM(qty) FROM movement WHERE moved_on <= ? GROUP BY card_finish_id HAVING SUM(qty) > 0`, day)
}

func sealedAt(ctx context.Context, db *sql.DB, day string) (map[int64]int, error) {
	return intMap(ctx, db, `SELECT product_id, COUNT(*) FROM product_holding
		WHERE acquired_on <= ? AND (opened_on IS NULL OR opened_on > ?) GROUP BY product_id`, day, day)
}

// price of a card finish: the Cardmarket quote while the link stands, else the hand-entered one.
func (f finish) quote(quotes map[int64]quote) (quote, bool) {
	if f.linked {
		if q, ok := quotes[f.id]; ok {
			return q, true
		}
	}
	if f.manual.Valid {
		return quote{price: int(f.manual.Int64), low: int(f.manual.Int64)}, true
	}
	return quote{}, false
}

// Snapshot computes and stores (replacing them) the day's points: "all" and one per set.
func Snapshot(ctx context.Context, db *sql.DB, day string) error {
	w, err := load(ctx, db)
	if err != nil {
		return err
	}
	prev := prevDay(day)
	pNow, err := quotesAt(ctx, db, "card", day)
	if err != nil {
		return err
	}
	// Against the close of the day before; a card first quoted today is compared with its first reading.
	pPrev, err := quotesSince(ctx, db, prev)
	if err != nil {
		return err
	}
	qNow, err := stockAt(ctx, db, day)
	if err != nil {
		return err
	}
	qPrev, err := stockAt(ctx, db, prev)
	if err != nil {
		return err
	}

	type acc struct{ now, before, market, count, fullset, remaining int }
	scopes := map[string]*acc{"all": {}}
	scope := func(code string) *acc {
		if scopes[code] == nil {
			scopes[code] = &acc{}
		}
		return scopes[code]
	}
	ownedCard := map[int64]bool{}
	for _, f := range w.finishes {
		if qNow[f.id] > 0 {
			ownedCard[f.card] = true
		}
	}
	for _, f := range w.finishes {
		s := scope(f.set)
		now, okNow := f.quote(pNow)
		before, okBefore := f.quote(pPrev)
		for _, a := range []*acc{s, scopes["all"]} {
			a.count += qNow[f.id]
			if okNow {
				a.now += qNow[f.id] * now.price
			}
			if okBefore {
				a.before += qPrev[f.id] * before.price
			}
			if okNow && okBefore {
				// On the copies held now: what came in today is counted in the flow at the price of
				// before, and its move of the day here, like the rest.
				a.market += qNow[f.id] * (now.price - before.price)
			}
			if f.isBase && okNow {
				a.fullset += now.price
				if !ownedCard[f.card] {
					a.remaining += now.low
				}
			}
		}
	}

	// Sealed products count once, at their sealed quote, in the global scope only.
	prodNow, err := quotesAt(ctx, db, "product", day)
	if err != nil {
		return err
	}
	prodPrev, err := quotesAt(ctx, db, "product", prev)
	if err != nil {
		return err
	}
	manual, err := intMap(ctx, db, `SELECT id, manual_cents FROM product WHERE manual_cents IS NOT NULL`)
	if err != nil {
		return err
	}
	sNow, err := sealedAt(ctx, db, day)
	if err != nil {
		return err
	}
	sPrev, err := sealedAt(ctx, db, prev)
	if err != nil {
		return err
	}
	price := func(m map[int64]quote, id int64) (int, bool) {
		if q, ok := m[id]; ok {
			return q.price, true
		}
		c, ok := manual[id]
		return c, ok
	}
	ids := map[int64]bool{}
	for id := range sNow {
		ids[id] = true
	}
	for id := range sPrev {
		ids[id] = true
	}
	all := scopes["all"]
	for id := range ids {
		now, okNow := price(prodNow, id)
		before, okBefore := price(prodPrev, id)
		if okNow {
			all.now += sNow[id] * now
		}
		if okBefore {
			all.before += sPrev[id] * before
		}
		if okNow && okBefore {
			all.market += sPrev[id] * (now - before)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for code, a := range scopes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO portfolio_snapshot
			(day, scope, owned_cents, remaining_cents, fullset_cents, market_effect_cents, flow_effect_cents, card_count)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (day, scope) DO UPDATE SET owned_cents = excluded.owned_cents, remaining_cents = excluded.remaining_cents,
			fullset_cents = excluded.fullset_cents, market_effect_cents = excluded.market_effect_cents,
			flow_effect_cents = excluded.flow_effect_cents, card_count = excluded.card_count`,
			day, code, a.now, a.remaining, a.fullset, a.market, a.now-a.before-a.market, a.count); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// History returns the stored points of a scope, oldest first; days > 0 keeps only the last ones.
func History(ctx context.Context, db *sql.DB, scope string, days int) ([]Point, error) {
	rows, err := db.QueryContext(ctx, `SELECT day, owned_cents, COALESCE(remaining_cents,0), COALESCE(fullset_cents,0),
		market_effect_cents, flow_effect_cents, card_count FROM portfolio_snapshot WHERE scope = ? ORDER BY day`, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Point{}
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.Day, &p.Owned, &p.Remaining, &p.Fullset, &p.Market, &p.Flow, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if days > 0 && len(out) > days {
		out = out[len(out)-days:]
	}
	return out, rows.Err()
}

// Mover is a card whose quote changed between the last two readings.
type Mover struct {
	Key    string `json:"key"`
	Set    string `json:"set"`
	Number string `json:"number"`
	Name   string `json:"name"`
	Finish string `json:"finish"`
	Qty    int    `json:"qty"`
	Price  int    `json:"price"`
	Prev   int    `json:"prev"`
	Delta  int    `json:"delta"` // euros won or lost on the copies owned, in cents
}

// Extreme is an owned card that reached its highest or lowest quote this week.
type Extreme struct {
	Key    string `json:"key"`
	Set    string `json:"set"`
	Number string `json:"number"`
	Name   string `json:"name"`
	Finish string `json:"finish"`
	Qty    int    `json:"qty"`
	Price  int    `json:"price"`
	Day    string `json:"day"`
}

// Summary is what the dashboard and the market screen show at the top.
type Summary struct {
	Day             string    `json:"day"`
	PriceDay        string    `json:"priceDay"` // last day with quotes, "" when there is none
	TotalCents      int       `json:"totalCents"`
	SealedCents     int       `json:"sealedCents"`
	Count           int       `json:"count"`
	Market1         int       `json:"market1"`
	Flow1           int       `json:"flow1"`
	Market7         int       `json:"market7"`
	Market30        int       `json:"market30"`
	Pct1            float64   `json:"pct1"`
	Pct7            float64   `json:"pct7"`
	Pct30           float64   `json:"pct30"`
	Unpriced        int       `json:"unpriced"`        // owned finishes without any quote
	NonEnglishCents int       `json:"nonEnglishCents"` // value priced at the English quote
	Up              []Mover   `json:"up"`
	Down            []Mover   `json:"down"`
	Up30            []Mover   `json:"up30"`    // same, against the quote of thirty days ago
	Down30          []Mover   `json:"down30"`  // (or of the first reading when the history is shorter)
	Since30         string    `json:"since30"` // day the thirty-day comparison really starts from
	Highs           []Extreme `json:"highs"`
	Lows            []Extreme `json:"lows"`
}

const (
	moverFloor = 10 // cents: below it a move is noise
	moverCount = 12
	minHistory = 5 // readings needed before a high or a low means anything
)

// Summarize refreshes the day's snapshot and reads the figures around it.
func Summarize(ctx context.Context, db *sql.DB, day string) (Summary, error) {
	s := Summary{Day: day, Up: []Mover{}, Down: []Mover{}, Up30: []Mover{}, Down30: []Mover{}, Highs: []Extreme{}, Lows: []Extreme{}}
	if err := Snapshot(ctx, db, day); err != nil {
		return s, err
	}
	h, err := History(ctx, db, "all", 0)
	if err != nil {
		return s, err
	}
	for i := len(h) - 1; i >= 0 && h[i].Day > day; i-- {
		h = h[:i]
	}
	if len(h) == 0 {
		return s, nil
	}
	last := h[len(h)-1]
	s.TotalCents, s.Count, s.Market1, s.Flow1 = last.Owned, last.Count, last.Market, last.Flow
	s.Pct1 = ratio(last.Market, last.Owned-last.Market)
	s.Market7, s.Pct7 = window(h, 7)
	s.Market30, s.Pct30 = window(h, 30)

	var priceDay, before sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT MAX(day) FROM price_point WHERE day <= ?`, endOf(day)).Scan(&priceDay); err != nil {
		return s, err
	}
	s.PriceDay = priceDay.String
	if err := db.QueryRowContext(ctx, `SELECT MAX(day) FROM price_point WHERE day < ?`, s.PriceDay).Scan(&before); err != nil {
		return s, err
	}

	w, err := load(ctx, db)
	if err != nil {
		return s, err
	}
	stock, err := stockAt(ctx, db, day)
	if err != nil {
		return s, err
	}
	now, err := quotesAt(ctx, db, "card", day)
	if err != nil {
		return s, err
	}
	// The movers are told on the same footing as the total: against the close of the day before.
	prev := map[int64]quote{}
	if before.Valid {
		if prev, err = quotesSince(ctx, db, prevDay(day)); err != nil {
			return s, err
		}
	}
	labels, err := labelsOf(ctx, db)
	if err != nil {
		return s, err
	}
	for _, f := range w.finishes {
		if stock[f.id] == 0 {
			continue
		}
		if _, ok := f.quote(now); !ok {
			s.Unpriced++
		}
	}
	s.Up, s.Down = moversBetween(w, stock, now, prev, labels)

	// The same over thirty days. A history younger than that is compared with its first reading.
	if month, first, err := monthAgo(ctx, db, day); err != nil {
		return s, err
	} else if first != "" && first < s.PriceDay {
		old, err := quotesSince(ctx, db, month)
		if err != nil {
			return s, err
		}
		s.Up30, s.Down30 = moversBetween(w, stock, now, old, labels)
		s.Since30 = max(month, dateOf(first))
	}

	// Value held in other languages, priced at the English quote.
	rows, err := db.QueryContext(ctx, `SELECT card_finish_id, SUM(qty) FROM movement
		WHERE moved_on <= ? AND lang <> 'EN' GROUP BY card_finish_id HAVING SUM(qty) > 0`, day)
	if err != nil {
		return s, err
	}
	foreign := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return s, err
		}
		foreign[id] = n
	}
	rows.Close()
	for _, f := range w.finishes {
		if n := foreign[f.id]; n > 0 {
			if q, ok := f.quote(now); ok {
				s.NonEnglishCents += n * q.price
			}
		}
	}

	sealed, err := sealedAt(ctx, db, day)
	if err != nil {
		return s, err
	}
	if len(sealed) > 0 {
		prod, err := quotesAt(ctx, db, "product", day)
		if err != nil {
			return s, err
		}
		manual, err := intMap(ctx, db, `SELECT id, manual_cents FROM product WHERE manual_cents IS NOT NULL`)
		if err != nil {
			return s, err
		}
		for id, n := range sealed {
			if q, ok := prod[id]; ok {
				s.SealedCents += n * q.price
			} else {
				s.SealedCents += n * manual[id]
			}
		}
	}

	if err := extremes(ctx, db, &s, stock, labels, w); err != nil {
		return s, err
	}
	return s, nil
}

func ratio(num, den int) float64 {
	if den <= 0 {
		return 0
	}
	return float64(num) / float64(den)
}

// window sums the market effect of the last n days and relates it to what the cards held on the
// first of them were worth at the prices of before.
func window(h []Point, n int) (int, float64) {
	if len(h) == 0 {
		return 0, 0
	}
	from := len(h) - n
	if from < 0 {
		from = 0
	}
	sum := 0
	for _, p := range h[from:] {
		sum += p.Market
	}
	first := h[from]
	return sum, ratio(sum, first.Owned-first.Market)
}

type label struct{ key, set, number, name, finish string }

func labelsOf(ctx context.Context, db *sql.DB) (map[int64]label, error) {
	rows, err := db.QueryContext(ctx, `SELECT cf.id, c.riftbound_id, s.code, c.collector_number, c.name, cf.finish
		FROM card_finish cf JOIN card c ON c.id = cf.card_id JOIN card_set s ON s.id = c.set_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]label{}
	for rows.Next() {
		var id int64
		var l label
		if err := rows.Scan(&id, &l.key, &l.set, &l.number, &l.name, &l.finish); err != nil {
			return nil, err
		}
		out[id] = l
	}
	return out, rows.Err()
}

func extremes(ctx context.Context, db *sql.DB, s *Summary, stock map[int64]int, labels map[int64]label, w world) error {
	weekAgo := s.Day
	if t, err := time.Parse("2006-01-02", s.Day); err == nil {
		weekAgo = t.AddDate(0, 0, -6).Format("2006-01-02")
	}
	rows, err := db.QueryContext(ctx, `WITH r AS (
			SELECT item_id, MAX(price_cents) AS hi, MIN(price_cents) AS lo FROM price_point
			WHERE item_kind = 'card' AND source = 'cardmarket' AND carried = 0 AND suspect = 0 AND day <= ?
			GROUP BY item_id HAVING COUNT(*) >= ? AND MAX(price_cents) > MIN(price_cents))
		SELECT p.item_id, r.hi, r.lo,
		       MAX(CASE WHEN p.price_cents = r.hi THEN p.day END), MAX(CASE WHEN p.price_cents = r.lo THEN p.day END)
		FROM price_point p JOIN r ON r.item_id = p.item_id
		WHERE p.item_kind = 'card' AND p.source = 'cardmarket' AND p.carried = 0 AND p.suspect = 0 AND p.day <= ?
		GROUP BY p.item_id`, endOf(s.Day), minHistory, endOf(s.Day))
	if err != nil {
		return err
	}
	defer rows.Close()
	linked := map[int64]bool{}
	for _, f := range w.finishes {
		linked[f.id] = f.linked
	}
	for rows.Next() {
		var id int64
		var hi, lo int
		var hiDay, loDay string
		if err := rows.Scan(&id, &hi, &lo, &hiDay, &loDay); err != nil {
			return err
		}
		qty := stock[id]
		if qty == 0 || !linked[id] {
			continue
		}
		l := labels[id]
		e := Extreme{Key: l.key, Set: l.set, Number: l.number, Name: l.name, Finish: l.finish, Qty: qty}
		if hiDay >= weekAgo {
			e.Price, e.Day = hi, hiDay
			s.Highs = append(s.Highs, e)
		}
		if loDay >= weekAgo {
			e.Price, e.Day = lo, loDay
			s.Lows = append(s.Lows, e)
		}
	}
	sort.Slice(s.Highs, func(i, j int) bool { return s.Highs[i].Price*s.Highs[i].Qty > s.Highs[j].Price*s.Highs[j].Qty })
	sort.Slice(s.Lows, func(i, j int) bool { return s.Lows[i].Price*s.Lows[i].Qty > s.Lows[j].Price*s.Lows[j].Qty })
	if len(s.Highs) > moverCount {
		s.Highs = s.Highs[:moverCount]
	}
	if len(s.Lows) > moverCount {
		s.Lows = s.Lows[:moverCount]
	}
	return rows.Err()
}
