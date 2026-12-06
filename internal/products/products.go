// Package products tracks sealed products: owned copies, sealed or opened,
// and the cards a product contains.
package products

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"riftbound/internal/ledger"
)

var ErrOpened = errors.New("déjà ouvert")

type Holding struct {
	ID         int64  `json:"id"`
	State      string `json:"state"` // sealed, opened
	AcquiredOn string `json:"acquiredOn"`
	OpenedOn   string `json:"openedOn"`
	PaidCents  *int   `json:"paidCents"` // paid for this copy, when the owner said so
}

type Content struct {
	Key        string `json:"key"`
	Finish     string `json:"finish"`
	Qty        int    `json:"qty"`
	Name       string `json:"name"`
	Set        string `json:"set"`
	Number     string `json:"number"`
	PriceCents *int   `json:"priceCents"`
}

type Product struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Lang          string    `json:"lang"`
	PriceCents    *int      `json:"priceCents"`  // sealed quote
	ManualCents   *int      `json:"manualCents"` // hand-entered quote
	Market        *int      `json:"market"`      // Cardmarket idProduct, when the box is one of its products
	ContentsCents int       `json:"contentsCents"`
	Contents      []Content `json:"contents"`
	Holdings      []Holding `json:"holdings"`
}

func nullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// List returns every product, owned ones first, then by name.
func List(ctx context.Context, db *sql.DB) ([]Product, error) {
	rows, err := db.QueryContext(ctx, `SELECT p.id, p.name, p.lang, p.manual_cents, p.cardmarket_id,
		(SELECT pp.price_cents FROM price_point pp WHERE pp.item_kind='product' AND pp.item_id=p.id AND pp.source='cardmarket'
		 ORDER BY pp.day DESC LIMIT 1)
		FROM product p ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	var out []Product
	index := map[int64]int{}
	for rows.Next() {
		p := Product{Contents: []Content{}, Holdings: []Holding{}}
		var manual, price, market sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Name, &p.Lang, &manual, &market, &price); err != nil {
			rows.Close()
			return nil, err
		}
		p.ManualCents, p.PriceCents, p.Market = nullInt(manual), nullInt(price), nullInt(market)
		if p.PriceCents == nil {
			p.PriceCents = p.ManualCents
		}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT pc.product_id, c.riftbound_id, cf.finish, pc.qty, c.name, s.code, c.collector_number, q.price_cents
		FROM product_card pc JOIN card_finish cf ON cf.id = pc.card_finish_id JOIN card c ON c.id = cf.card_id
		JOIN card_set s ON s.id = c.set_id LEFT JOIN card_quote q ON q.card_finish_id = cf.id
		ORDER BY s.code, c.number_int, c.collector_number`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pid int64
		var c Content
		var price sql.NullInt64
		if err := rows.Scan(&pid, &c.Key, &c.Finish, &c.Qty, &c.Name, &c.Set, &c.Number, &price); err != nil {
			rows.Close()
			return nil, err
		}
		c.PriceCents = nullInt(price)
		p := &out[index[pid]]
		p.Contents = append(p.Contents, c)
		if c.PriceCents != nil {
			p.ContentsCents += c.Qty * *c.PriceCents
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT h.id, h.product_id, h.state, h.acquired_on, COALESCE(h.opened_on,''),
		(SELECT pu.paid_cents FROM purchase pu WHERE pu.kind = 'holding' AND pu.ref_id = h.id) FROM product_holding h ORDER BY h.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var h Holding
		var paid sql.NullInt64
		if err := rows.Scan(&h.ID, &pid, &h.State, &h.AcquiredOn, &h.OpenedOn, &paid); err != nil {
			return nil, err
		}
		h.PaidCents = nullInt(paid)
		if i, ok := index[pid]; ok {
			out[i].Holdings = append(out[i].Holdings, h)
		}
	}
	if out == nil {
		out = []Product{}
	}
	return out, rows.Err()
}

// Acquire records one sealed copy.
func Acquire(ctx context.Context, db *sql.DB, productID int64, day string) (int64, error) {
	res, err := db.ExecContext(ctx, `INSERT INTO product_holding (product_id, state, acquired_on)
		SELECT id, 'sealed', ? FROM product WHERE id = ?`, day, productID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ledger.ErrNotFound
	}
	return res.LastInsertId()
}

// Open marks a sealed copy as opened and enters its cards in the collection,
// in the product's language, as one batch of the journal.
func Open(ctx context.Context, db *sql.DB, holdingID int64, day string) (added int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var productID int64
	var state, lang, name string
	err = tx.QueryRowContext(ctx, `SELECT h.product_id, h.state, p.lang, p.name FROM product_holding h JOIN product p ON p.id = h.product_id
		WHERE h.id = ?`, holdingID).Scan(&productID, &state, &lang, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ledger.ErrNotFound
	} else if err != nil {
		return 0, err
	}
	if state != "sealed" {
		return 0, ErrOpened
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.riftbound_id, cf.finish, pc.qty FROM product_card pc
		JOIN card_finish cf ON cf.id = pc.card_finish_id JOIN card c ON c.id = cf.card_id WHERE pc.product_id = ?`, productID)
	if err != nil {
		return 0, err
	}
	var inputs []ledger.Input
	batch := fmt.Sprintf("coffret-%d", holdingID)
	for rows.Next() {
		in := ledger.Input{Lang: lang, Origin: "coffret", Note: name, Batch: batch}
		if err := rows.Scan(&in.Key, &in.Finish, &in.Qty); err != nil {
			rows.Close()
			return 0, err
		}
		inputs = append(inputs, in)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(inputs) == 0 {
		return 0, &ledger.InputError{Msg: "les cartes de ce produit ne sont pas renseignées : complète sa fiche avant de l'ouvrir"}
	}
	for _, in := range inputs {
		if _, err := ledger.AddTx(ctx, tx, in, day); err != nil {
			return 0, err
		}
		added += in.Qty
	}
	if _, err := tx.ExecContext(ctx, `UPDATE product_holding SET state = 'opened', opened_on = ? WHERE id = ?`, day, holdingID); err != nil {
		return 0, err
	}
	return added, tx.Commit()
}

// MarkOpened records that a sealed copy was opened without entering any card: a box of boosters,
// or one opened before the collection was kept here, whose cards are already in it.
func MarkOpened(ctx context.Context, db *sql.DB, holdingID int64, day string) error {
	res, err := db.ExecContext(ctx, `UPDATE product_holding SET state = 'opened', opened_on = ? WHERE id = ? AND state = 'sealed'`, day, holdingID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	var state string
	if err := db.QueryRowContext(ctx, `SELECT state FROM product_holding WHERE id = ?`, holdingID).Scan(&state); errors.Is(err, sql.ErrNoRows) {
		return ledger.ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrOpened
}

// Remove takes a copy off the list, sealed or opened, and returns how many cards left with it:
// the cards an opening entered go out of the collection, as one undo of the journal. When some
// of them are no longer there, nothing is done.
func Remove(ctx context.Context, db *sql.DB, holdingID int64, day string) (int, error) {
	var line int64
	var qty int
	err := db.QueryRowContext(ctx, `SELECT min(m.id), sum(m.qty) FROM movement m
		WHERE m.batch = ? AND m.reverses IS NULL AND NOT EXISTS (SELECT 1 FROM movement r WHERE r.reverses = m.id)
		HAVING count(*) > 0`, fmt.Sprintf("coffret-%d", holdingID)).Scan(&line, &qty)
	if err == nil {
		// Undoing the opening takes the cards out and seals the box again; it then goes like a sealed one.
		if _, err := ledger.Undo(ctx, db, line, day); err != nil {
			return 0, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := db.ExecContext(ctx, `DELETE FROM product_holding WHERE id = ?`, holdingID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ledger.ErrNotFound
	}
	return qty, nil
}

// Update sets the language, the hand-entered quote and, when contents is not nil, the list of cards.
type Update struct {
	Lang        string         `json:"lang"`
	ManualCents *int           `json:"manualCents"`
	Contents    []ContentInput `json:"contents"`
}

type ContentInput struct {
	Key    string `json:"key"`
	Finish string `json:"finish"`
	Qty    int    `json:"qty"`
}

func Save(ctx context.Context, db *sql.DB, productID int64, u Update) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if u.Lang == "" {
		u.Lang = "EN"
	}
	if u.Lang != "EN" && u.Lang != "FR" && u.Lang != "ZH" {
		return &ledger.InputError{Msg: "langue inconnue : " + u.Lang}
	}
	res, err := tx.ExecContext(ctx, `UPDATE product SET lang = ?, manual_cents = ? WHERE id = ?`, u.Lang, u.ManualCents, productID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.ErrNotFound
	}
	if u.Contents != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM product_card WHERE product_id = ?`, productID); err != nil {
			return err
		}
		for _, c := range u.Contents {
			if c.Qty <= 0 {
				c.Qty = 1
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO product_card (product_id, card_finish_id, qty)
				SELECT ?, cf.id, ? FROM card_finish cf JOIN card c ON c.id = cf.card_id
				WHERE c.riftbound_id = ? AND (cf.finish = ? OR (? = '' AND cf.finish = c.base_finish))
				ON CONFLICT DO UPDATE SET qty = qty + excluded.qty`, productID, c.Qty, c.Key, c.Finish, c.Finish)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return &ledger.InputError{Msg: "carte ou finition inconnue : " + c.Key + " " + c.Finish}
			}
		}
	}
	return tx.Commit()
}

// named picks the products sold under a name, in any language ("Jinx Champion Deck (French)"),
// that have no card inside yet.
const named = `SELECT p.id FROM product p WHERE (p.name = ?1 OR p.name LIKE ?1 || ' (%)')
	AND NOT EXISTS (SELECT 1 FROM product_card pc WHERE pc.product_id = p.id)`

// Wanting reports whether a product of that name still has no card inside.
func Wanting(ctx context.Context, db *sql.DB, name string) bool {
	var id int64
	return db.QueryRowContext(ctx, named+` LIMIT 1`, name).Scan(&id) == nil
}

// Fill gives the products of that name that have no card inside the cards a source lists for
// them, and returns how many it filled. What was entered by hand is never touched. A card the
// catalogue does not know leaves the products empty: half a list would pass for the whole.
func Fill(ctx context.Context, db *sql.DB, name string, lines []ContentInput) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, named, name)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		for _, c := range lines {
			res, err := tx.ExecContext(ctx, `INSERT INTO product_card (product_id, card_finish_id, qty)
				SELECT ?, cf.id, ? FROM card_finish cf JOIN card c ON c.id = cf.card_id
				WHERE c.riftbound_id = ? AND cf.finish = ?
				ON CONFLICT DO UPDATE SET qty = qty + excluded.qty`, id, c.Qty, c.Key, c.Finish)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return 0, fmt.Errorf("%s : carte ou finition inconnue du catalogue (%s %s)", name, c.Key, c.Finish)
			}
		}
	}
	return len(ids), tx.Commit()
}

// FillRaritySets gives Cardmarket's "<set>: Common Set", "... Rare Set", "... Full Set" and the
// like one copy of each base card of that rarity, in the finish of the full set. Only the
// products still empty; returns how many it filled.
func FillRaritySets(ctx context.Context, db *sql.DB) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	type target struct {
		product, set int64
		rarity       string
	}
	var targets []target
	for _, r := range []string{"Common", "Uncommon", "Rare", "Epic", "Full"} {
		rows, err := tx.QueryContext(ctx, `SELECT p.id, s.id FROM product p JOIN card_set s ON p.name = s.name || ': ' || ? || ' Set'
			WHERE NOT EXISTS (SELECT 1 FROM product_card pc WHERE pc.product_id = p.id)`, r)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			t := target{rarity: r}
			if err := rows.Scan(&t.product, &t.set); err != nil {
				rows.Close()
				return 0, err
			}
			targets = append(targets, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}
	filled := 0
	for _, t := range targets {
		res, err := tx.ExecContext(ctx, `INSERT INTO product_card (product_id, card_finish_id, qty)
			SELECT ?1, cf.id, 1 FROM card c
			JOIN card_finish cf ON cf.card_id = c.id AND cf.finish = c.base_finish
			WHERE c.set_id = ?2 AND c.is_base = 1 AND (?3 = 'Full' OR c.rarity = ?3)`, t.product, t.set, t.rarity)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			filled++
		}
	}
	return filled, tx.Commit()
}
