// Package catalogue holds the card model shared by the catalogue sources and writes it to the database.
package catalogue

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

// Set is a card set as a source describes it.
type Set struct {
	Code, Name, ReleasedOn string
}

// Card is one printing as a source describes it.
type Card struct {
	Key       string // stable lowercase identifier: "ogn-007a", "ogn-303*", "opp-199-221"
	SetCode   string // OGN, RAD, OGN-NN, OPP...
	Number    string // as printed: "007a", "303*", "R01", "263-Worlds"
	NumberInt *int   // leading numeric part, nil when there is none
	SetTotal  *int   // N of the printed "001/N", nil when the source does not give it

	Name, Type, Supertype, Rarity, Variant string
	Domains                                []string
	Energy, Might, Power                   *int
	AlternateArt, Overnumbered, Signature  bool

	Finishes                  []string // subset of {"normal","foil"}, never empty
	CardmarketID, TCGPlayerID *int
	ImageURL                  string
	SpareImageURL             string // used only when no source gave ImageURL
	Source                    string // "openrift" or "rifthunt"
}

// Text is what one card says in one language, as printed.
type Text struct {
	Card          string // the card's English name, as Card.Name
	Lang          string // EN, TC (traditional Chinese), SC (simplified Chinese)
	Name          string // the name printed in that language
	Rules, Effect string
}

// Ban is a card banned from constructed tournaments.
type Ban struct {
	Card   string // the card's English name, as Card.Name
	Since  string // YYYY-MM-DD
	Reason string
}

// ImportBans replaces the list of banned cards. known is false when the source did not say:
// the list is then left as it is, where an empty list from a source that speaks empties it.
func ImportBans(ctx context.Context, db *sql.DB, bans []Ban, known bool) error {
	if !known {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_ban`); err != nil {
		return err
	}
	for _, b := range bans {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO card_ban (card_name, banned_on, reason) VALUES (?, ?, ?)`, b.Card, b.Since, b.Reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ImportTexts replaces the printed texts kept. An empty list leaves them as they are: a source
// that stops giving texts must not empty the translations.
func ImportTexts(ctx context.Context, db *sql.DB, texts []Text) error {
	if len(texts) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_text`); err != nil {
		return err
	}
	for _, t := range texts {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO card_text (card_name, lang, printed_name, rules, effect) VALUES (?, ?, ?, ?, ?)`,
			t.Card, t.Lang, t.Name, t.Rules, t.Effect); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Stats sums up one Import call.
type Stats struct {
	Sets, Cards, NewCards int
}

// minBaseSize is the smallest printed total that counts as a numbered base set.
// Below it a set is an annex (promos, box cards) and has no base counter.
const minBaseSize = 10

// BaseFinish is the finish that counts for the base full set: non-foil for
// commons and uncommons, foil above. When the card does not exist in that
// finish, it is the one that exists.
func BaseFinish(rarity string, finishes []string) string {
	want := "foil"
	if rarity == "Common" || rarity == "Uncommon" {
		want = "normal"
	}
	if len(finishes) == 0 || slices.Contains(finishes, want) {
		return want
	}
	return finishes[0]
}

// Import upserts sets and cards in one transaction. It never deletes a card
// and leaves user-owned fields (hidden, image_path, off_catalogue) alone.
func Import(ctx context.Context, db *sql.DB, sets []Set, cards []Card, today string) (Stats, error) {
	var st Stats
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return st, err
	}
	defer tx.Rollback()

	var before int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM card`).Scan(&before); err != nil {
		return st, err
	}

	for _, s := range sets {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_set (code, name, released_on) VALUES (?, ?, NULLIF(?, ''))
			ON CONFLICT(code) DO UPDATE SET
			  name = excluded.name,
			  released_on = COALESCE(excluded.released_on, card_set.released_on)`,
			s.Code, s.Name, s.ReleasedOn); err != nil {
			return st, fmt.Errorf("set %s: %w", s.Code, err)
		}
	}
	st.Sets = len(sets)

	// Printed totals seen in this call, per set: the base size is the most frequent one.
	totals := map[string]map[int]int{}
	setIDs := map[string]int64{}
	setID := func(code string) (int64, error) {
		if id, ok := setIDs[code]; ok {
			return id, nil
		}
		// A card may name a set the source did not list: create it under its code.
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO card_set (code, name) VALUES (?, ?)`, code, code); err != nil {
			return 0, err
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM card_set WHERE code = ?`, code).Scan(&id); err != nil {
			return 0, err
		}
		setIDs[code] = id
		return id, nil
	}

	for _, c := range cards {
		if c.Key == "" || c.SetCode == "" || len(c.Finishes) == 0 {
			return st, fmt.Errorf("carte invalide (clé %q, set %q, %d finition)", c.Key, c.SetCode, len(c.Finishes))
		}
		sid, err := setID(c.SetCode)
		if err != nil {
			return st, fmt.Errorf("carte %s: %w", c.Key, err)
		}
		if c.SetTotal != nil && isBaseCandidate(c) {
			if totals[c.SetCode] == nil {
				totals[c.SetCode] = map[int]int{}
			}
			totals[c.SetCode][*c.SetTotal]++
		}
		domains, _ := json.Marshal(append([]string{}, c.Domains...))
		var cardID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO card (riftbound_id, set_id, collector_number, number_int, name, type, supertype, rarity,
			                  domains, energy, might, power, alternate_art, overnumbered, signature,
			                  variant, source, base_finish, cm_hint, updated_on)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?)
			ON CONFLICT(riftbound_id) DO UPDATE SET
			  set_id = excluded.set_id, collector_number = excluded.collector_number, number_int = excluded.number_int,
			  name = excluded.name, type = excluded.type, supertype = excluded.supertype, rarity = excluded.rarity,
			  domains = excluded.domains, energy = excluded.energy, might = excluded.might, power = excluded.power,
			  alternate_art = excluded.alternate_art, overnumbered = excluded.overnumbered, signature = excluded.signature,
			  variant = excluded.variant, source = excluded.source, base_finish = excluded.base_finish,
			  cm_hint = excluded.cm_hint, updated_on = excluded.updated_on
			RETURNING id`,
			c.Key, sid, c.Number, c.NumberInt, c.Name, c.Type, c.Supertype, c.Rarity,
			string(domains), c.Energy, c.Might, c.Power, c.AlternateArt, c.Overnumbered, c.Signature,
			c.Variant, c.Source, BaseFinish(c.Rarity, c.Finishes), c.CardmarketID, today).Scan(&cardID)
		if err != nil {
			return st, fmt.Errorf("carte %s: %w", c.Key, err)
		}
		for _, f := range c.Finishes {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO card_finish (card_id, finish, tcgplayer_id) VALUES (?, ?, ?)
				ON CONFLICT(card_id, finish) DO UPDATE SET tcgplayer_id = excluded.tcgplayer_id`,
				cardID, f, c.TCGPlayerID); err != nil {
				return st, fmt.Errorf("carte %s (%s): %w", c.Key, f, err)
			}
		}
	}
	st.Cards = len(cards)

	for code, sid := range setIDs {
		if err := rebuildBaseSet(ctx, tx, sid, mostFrequent(totals[code])); err != nil {
			return st, err
		}
	}

	var after int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM card`).Scan(&after); err != nil {
		return st, err
	}
	st.NewCards = after - before
	return st, tx.Commit()
}

// baseCandidate selects the plain numbered standard printings of a set:
// three digits, no letter or star suffix, no variant flag.
const baseCandidate = `set_id = ? AND collector_number GLOB '[0-9][0-9][0-9]' AND variant = 'Standard'
	AND alternate_art = 0 AND overnumbered = 0 AND signature = 0 AND number_int IS NOT NULL`

var threeDigits = regexp.MustCompile(`^[0-9]{3}$`)

// isBaseCandidate is baseCandidate for a card not yet in the database.
func isBaseCandidate(c Card) bool {
	return threeDigits.MatchString(c.Number) && c.Variant == "Standard" && c.NumberInt != nil &&
		!c.AlternateArt && !c.Overnumbered && !c.Signature
}

func mostFrequent(counts map[int]int) *int {
	best, n := 0, 0
	for total, count := range counts {
		if count > n || (count == n && total > best) {
			best, n = total, count
		}
	}
	if n == 0 {
		return nil
	}
	return &best
}

// rebuildBaseSet flags the base cards of a set: the plain numbers 1..N, N being
// the total printed on the cards. total is nil when this import brought none;
// the size already known is then kept.
func rebuildBaseSet(ctx context.Context, tx *sql.Tx, setID int64, total *int) error {
	if total != nil {
		var size any = *total
		if *total < minBaseSize {
			size = nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE card_set SET base_size = ? WHERE id = ?`, size, setID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE card SET is_base = 0 WHERE set_id = ?`, setID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE card SET is_base = 1 WHERE `+baseCandidate+`
		AND number_int BETWEEN 1 AND COALESCE((SELECT base_size FROM card_set WHERE id = ?), 0)`, setID, setID)
	return err
}
