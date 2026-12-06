package cardmarket

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MatchStats counts the single-card products after a Match.
type MatchStats struct {
	Products  int // single-card products in the snapshot
	Matched   int // attached to a card
	Unmatched int // attached to nothing and not ignored
	Conflicts int // claimed by several cards, left unattached
}

// Match registers every product of the snapshot and attaches single-card
// products to the card that names them (card.cm_hint).
//
// Automatic links are rebuilt on every call, so they follow a correction made
// by the catalogue source. Manual links and ignored products are never touched.
func Match(ctx context.Context, db *sql.DB, snap *Snapshot, today string) (MatchStats, error) {
	var st MatchStats
	if snap == nil || len(snap.Singles) == 0 {
		return st, errors.New("cardmarket: relevé sans produit")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return st, err
	}
	defer tx.Rollback()

	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO cardmarket_product (id_product, name, id_category, id_expansion, date_added, first_seen, last_seen)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?)
		ON CONFLICT(id_product) DO UPDATE SET
		  name = excluded.name, id_category = excluded.id_category, id_expansion = excluded.id_expansion,
		  date_added = excluded.date_added, last_seen = excluded.last_seen`)
	if err != nil {
		return st, err
	}
	defer upsert.Close()
	for _, list := range [][]Product{snap.Singles, snap.NonSingles} {
		for _, p := range list {
			if _, err := upsert.ExecContext(ctx, p.ID, p.Name, p.Category, p.Expansion, p.DateAdded, today, today); err != nil {
				return st, fmt.Errorf("produit %d: %w", p.ID, err)
			}
		}
	}

	// Sealed products: one catalogue product each.
	for _, p := range snap.NonSingles {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO product (name, cardmarket_id) VALUES (?, ?)
			ON CONFLICT(cardmarket_id) WHERE cardmarket_id IS NOT NULL DO UPDATE SET name = excluded.name`,
			p.Name, p.ID); err != nil {
			return st, fmt.Errorf("produit scellé %d: %w", p.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE cardmarket_product
			SET product_id = (SELECT id FROM product WHERE cardmarket_id = ?), card_id = NULL, match_kind = 'auto'
			WHERE id_product = ?`, p.ID, p.ID); err != nil {
			return st, fmt.Errorf("produit scellé %d: %w", p.ID, err)
		}
	}

	// Single cards: drop automatic links, then rebuild them from the hints.
	if _, err := tx.ExecContext(ctx, `
		UPDATE cardmarket_product SET card_id = NULL, match_kind = NULL
		WHERE match_kind = 'auto' AND product_id IS NULL`); err != nil {
		return st, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT c.cm_hint, MIN(c.id), COUNT(*)
		FROM card c
		JOIN cardmarket_product p ON p.id_product = c.cm_hint AND p.match_kind IS NULL AND p.product_id IS NULL
		WHERE c.id NOT IN (SELECT card_id FROM cardmarket_product WHERE match_kind = 'manual' AND card_id IS NOT NULL)
		GROUP BY c.cm_hint`)
	if err != nil {
		return st, err
	}
	type claim struct{ product, card int64 }
	var claims []claim
	for rows.Next() {
		var product, cardID int64
		var n int
		if err := rows.Scan(&product, &cardID, &n); err != nil {
			rows.Close()
			return st, err
		}
		if n > 1 {
			st.Conflicts++
			continue
		}
		claims = append(claims, claim{product, cardID})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	for _, c := range claims {
		if _, err := tx.ExecContext(ctx, `UPDATE cardmarket_product SET card_id = ?, match_kind = 'auto' WHERE id_product = ?`,
			c.card, c.product); err != nil {
			return st, fmt.Errorf("produit %d: %w", c.product, err)
		}
	}

	if err := refreshFinishes(ctx, tx); err != nil {
		return st, err
	}
	st.Products = len(snap.Singles)
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(card_id IS NOT NULL), 0),
		       COALESCE(SUM(card_id IS NULL AND match_kind IS NULL), 0)
		FROM cardmarket_product WHERE product_id IS NULL`).Scan(&st.Matched, &st.Unmatched); err != nil {
		return st, err
	}
	return st, tx.Commit()
}

// refreshFinishes copies the mapping onto card_finish, where the price reader looks.
func refreshFinishes(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE card_finish SET cardmarket_id =
		  (SELECT p.id_product FROM cardmarket_product p WHERE p.card_id = card_finish.card_id)`)
	return err
}

// SetManual attaches a single-card product to a card by hand. The link
// survives every later Match.
func SetManual(ctx context.Context, db *sql.DB, idProduct int, cardKey string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var cardID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM card WHERE riftbound_id = ?`, cardKey).Scan(&cardID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("carte inconnue: %s", cardKey)
		}
		return err
	}
	if err := singleProduct(ctx, tx, idProduct); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cardmarket_product SET card_id = NULL, match_kind = NULL WHERE card_id = ?`, cardID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cardmarket_product SET card_id = ?, match_kind = 'manual' WHERE id_product = ?`, cardID, idProduct); err != nil {
		return err
	}
	if err := refreshFinishes(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Ignore marks a single-card product as not worth attaching.
func Ignore(ctx context.Context, db *sql.DB, idProduct int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := singleProduct(ctx, tx, idProduct); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cardmarket_product SET card_id = NULL, match_kind = 'ignored' WHERE id_product = ?`, idProduct); err != nil {
		return err
	}
	if err := refreshFinishes(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func singleProduct(ctx context.Context, tx *sql.Tx, idProduct int) error {
	var sealed sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT product_id FROM cardmarket_product WHERE id_product = ?`, idProduct).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("produit Cardmarket inconnu: %d (lancer un sync d'abord)", idProduct)
	}
	if err != nil {
		return err
	}
	if sealed.Valid {
		return fmt.Errorf("le produit %d est un produit scellé, pas une carte", idProduct)
	}
	return nil
}

// Unmatched is a single-card product attached to nothing.
type Unmatched struct {
	ID, Expansion int
	Name          string
}

// ListUnmatched returns the single-card products that are neither attached nor ignored.
func ListUnmatched(ctx context.Context, db *sql.DB) ([]Unmatched, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id_product, id_expansion, name FROM cardmarket_product
		WHERE product_id IS NULL AND card_id IS NULL AND match_kind IS NULL
		ORDER BY id_expansion, name, id_product`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Unmatched
	for rows.Next() {
		var u Unmatched
		if err := rows.Scan(&u.ID, &u.Expansion, &u.Name); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
