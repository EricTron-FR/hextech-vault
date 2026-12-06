package api

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http"
	"strings"

	"riftbound/internal/alerts"
	"riftbound/internal/ledger"
)

// ---- wishlist (cards wanted beyond the set objectives)

type wishJSON struct {
	Key    string `json:"key"`
	Qty    int    `json:"qty"`
	Reason string `json:"reason"`
	// MaxCents is the price at or under which the owner is told; nil = no alert.
	MaxCents *int `json:"maxCents"`
	// AlertCents is the price that was told, while the card stays at or under MaxCents; nil = nothing to tell.
	AlertCents *int   `json:"alertCents"`
	AlertOn    string `json:"alertOn"`
	AlertSeen  bool   `json:"alertSeen"`
}

func (s *Server) wishes(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT c.riftbound_id, w.qty, COALESCE(w.reason,''), w.max_cents, w.alerted_cents, COALESCE(w.alerted_on,''), w.alert_seen FROM wish w JOIN card c ON c.id = w.card_id ORDER BY c.riftbound_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []wishJSON{}
	for rows.Next() {
		var v wishJSON
		if err := rows.Scan(&v.Key, &v.Qty, &v.Reason, &v.MaxCents, &v.AlertCents, &v.AlertOn, &v.AlertSeen); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Server) putWish(w http.ResponseWriter, r *http.Request) (any, error) {
	var in wishJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Qty <= 0 {
		in.Qty = 1
	}
	if in.MaxCents != nil && *in.MaxCents <= 0 {
		in.MaxCents = nil
	}
	// A new threshold starts a new watch: what was told for the old one no longer counts.
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO wish (card_id, qty, reason, max_cents)
		SELECT id, ?, NULLIF(?, ''), ? FROM card WHERE riftbound_id = ?
		ON CONFLICT(card_id) DO UPDATE SET qty = excluded.qty, reason = excluded.reason,
			alerted_cents = CASE WHEN max_cents IS excluded.max_cents THEN alerted_cents END, max_cents = excluded.max_cents`,
		in.Qty, in.Reason, in.MaxCents, strings.ToLower(r.PathValue("key")))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	// A price the card already has is told now rather than at the next reading.
	if _, err := alerts.Raise(r.Context(), s.DB, s.day()); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) wishesSeen(w http.ResponseWriter, r *http.Request) (any, error) {
	return map[string]bool{"ok": true}, alerts.Seen(r.Context(), s.DB)
}

func (s *Server) deleteWish(w http.ResponseWriter, r *http.Request) (any, error) {
	_, err := s.DB.ExecContext(r.Context(), `DELETE FROM wish WHERE card_id = (SELECT id FROM card WHERE riftbound_id = ?)`, strings.ToLower(r.PathValue("key")))
	return map[string]bool{"ok": true}, err
}

// ---- decks

type deckCardJSON struct {
	Key  string `json:"key"`
	Zone string `json:"zone"` // main, runes, side, battlefield
	Qty  int    `json:"qty"`
}

type deckJSON struct {
	ID     int64          `json:"id"`
	Name   string         `json:"name"`
	Legend string         `json:"legend"` // card key, "" when none
	Cards  []deckCardJSON `json:"cards"`
	// Nil in a save that does not carry them (an older screen): what is kept stays.
	Notes     *string            `json:"notes,omitempty"`
	CardNotes *map[string]string `json:"cardNotes,omitempty"`
}

func (s *Server) decks(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.name, COALESCE(c.riftbound_id,''), d.notes, d.card_notes FROM deck d LEFT JOIN card c ON c.id = d.legend ORDER BY d.name, d.id`)
	if err != nil {
		return nil, err
	}
	out := []*deckJSON{}
	byID := map[int64]*deckJSON{}
	for rows.Next() {
		d := &deckJSON{Cards: []deckCardJSON{}}
		var notes, cardNotes string
		if err := rows.Scan(&d.ID, &d.Name, &d.Legend, &notes, &cardNotes); err != nil {
			rows.Close()
			return nil, err
		}
		byName := map[string]string{}
		json.Unmarshal([]byte(cardNotes), &byName)
		d.Notes, d.CardNotes = &notes, &byName
		out = append(out, d)
		byID[d.ID] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT dc.deck_id, c.riftbound_id, dc.zone, dc.qty FROM deck_card dc JOIN card c ON c.id = dc.card_id
		ORDER BY dc.zone, c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c deckCardJSON
		if err := rows.Scan(&id, &c.Key, &c.Zone, &c.Qty); err != nil {
			return nil, err
		}
		if d := byID[id]; d != nil {
			d.Cards = append(d.Cards, c)
		}
	}
	return out, rows.Err()
}

func (s *Server) createDeck(w http.ResponseWriter, r *http.Request) (any, error) {
	var in deckJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Nouveau deck"
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO deck (name) VALUES (?)`, strings.TrimSpace(in.Name))
	if err != nil {
		return nil, err
	}
	in.ID, _ = res.LastInsertId()
	return s.writeDeck(r, in)
}

func (s *Server) saveDeck(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in deckJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.ID = id
	return s.writeDeck(r, in)
}

var zones = map[string]bool{"main": true, "champion": true, "runes": true, "side": true, "battlefield": true}

func (s *Server) writeDeck(r *http.Request, d deckJSON) (any, error) {
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if strings.TrimSpace(d.Name) == "" {
		return nil, &ledger.InputError{Msg: "le deck doit avoir un nom"}
	}
	res, err := tx.ExecContext(ctx, `UPDATE deck SET name = ?, legend = (SELECT id FROM card WHERE riftbound_id = ?) WHERE id = ?`,
		strings.TrimSpace(d.Name), strings.ToLower(d.Legend), d.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	if d.Notes != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE deck SET notes = ? WHERE id = ?`, strings.TrimSpace(*d.Notes), d.ID); err != nil {
			return nil, err
		}
	}
	if d.CardNotes != nil {
		kept := map[string]string{}
		for name, note := range *d.CardNotes {
			if note = strings.TrimSpace(note); note != "" {
				kept[name] = note
			}
		}
		b, _ := json.Marshal(kept)
		if _, err := tx.ExecContext(ctx, `UPDATE deck SET card_notes = ? WHERE id = ?`, string(b), d.ID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM deck_card WHERE deck_id = ?`, d.ID); err != nil {
		return nil, err
	}
	for _, c := range d.Cards {
		if c.Zone == "" {
			c.Zone = "main"
		}
		if !zones[c.Zone] || c.Qty <= 0 {
			return nil, &ledger.InputError{Msg: fmt.Sprintf("ligne de deck invalide : %s ×%d (%s)", c.Key, c.Qty, c.Zone)}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO deck_card (deck_id, card_id, zone, qty)
			SELECT ?, id, ?, ? FROM card WHERE riftbound_id = ?
			ON CONFLICT DO UPDATE SET qty = qty + excluded.qty`, d.ID, c.Zone, c.Qty, strings.ToLower(c.Key))
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, &ledger.InputError{Msg: "carte inconnue : " + c.Key}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]int64{"id": d.ID}, nil
}

func (s *Server) deleteDeck(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM deck WHERE id = ?`, id)
	return map[string]bool{"ok": true}, err
}

// ---- CSV export: the data is never locked in the app

func euros(cents sql.NullInt64) string {
	if !cents.Valid {
		return ""
	}
	return fmt.Sprintf("%d.%02d", cents.Int64/100, cents.Int64%100)
}

func (s *Server) csv(w http.ResponseWriter, r *http.Request, name string, header []string, query string, row func(*sql.Rows) ([]string, error)) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+"-"+s.day()+`.csv"`)
	w.Write([]byte("\xEF\xBB\xBF")) // byte order mark: without it Excel garbles the accents
	out := csv.NewWriter(w)
	out.Write(header)
	for rows.Next() {
		rec, err := row(rows)
		if err != nil {
			return nil, nil // headers are sent: stop the file here
		}
		out.Write(rec)
	}
	out.Flush()
	return nil, nil
}

func (s *Server) exportCollection(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.csv(w, r, "riftbound-collection",
		[]string{"set", "numero", "nom", "rarete", "finition", "langue", "quantite", "cote_eur", "valeur_eur"},
		`SELECT s.code, c.collector_number, c.name, COALESCE(c.rarity,''), cf.finish, h.lang, h.qty, q.price_cents, h.qty * q.price_cents
		 FROM holding h JOIN card_finish cf ON cf.id = h.card_finish_id JOIN card c ON c.id = cf.card_id
		 JOIN card_set s ON s.id = c.set_id LEFT JOIN card_quote q ON q.card_finish_id = cf.id
		 ORDER BY s.id, c.number_int, c.collector_number, cf.finish, h.lang`,
		func(rows *sql.Rows) ([]string, error) {
			var set, num, name, rarity, finish, lang string
			var qty int
			var price, value sql.NullInt64
			err := rows.Scan(&set, &num, &name, &rarity, &finish, &lang, &qty, &price, &value)
			return []string{set, num, name, rarity, finish, lang, fmt.Sprint(qty), euros(price), euros(value)}, err
		})
}

func (s *Server) exportJournal(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.csv(w, r, "riftbound-journal",
		[]string{"id", "date", "set", "numero", "nom", "finition", "langue", "quantite", "origine", "note", "lot", "annule_la_ligne"},
		`SELECT m.id, m.moved_on, s.code, c.collector_number, c.name, cf.finish, m.lang, m.qty, COALESCE(m.origin,''), COALESCE(m.note,''),
		        COALESCE(m.batch,''), COALESCE(m.reverses,'')
		 FROM movement m JOIN card_finish cf ON cf.id = m.card_finish_id JOIN card c ON c.id = cf.card_id
		 JOIN card_set s ON s.id = c.set_id ORDER BY m.id`,
		func(rows *sql.Rows) ([]string, error) {
			var id, qty int
			var day, set, num, name, finish, lang, origin, note, batch, rev string
			err := rows.Scan(&id, &day, &set, &num, &name, &finish, &lang, &qty, &origin, &note, &batch, &rev)
			return []string{fmt.Sprint(id), day, set, num, name, finish, lang, fmt.Sprint(qty), origin, note, batch, rev}, err
		})
}

// scan compares a photo of a card (JPEG, the card upright in the frame) with the catalogue's
// pictures and answers the closest cards. It writes nothing.
func (s *Server) scan(w http.ResponseWriter, r *http.Request) (any, error) {
	if s.Scan == nil || !s.Scan.Ready() {
		return nil, &ledger.InputError{Msg: "le scanner prépare les images du catalogue, réessaie dans quelques secondes"}
	}
	img, err := jpeg.Decode(http.MaxBytesReader(w, r.Body, 3<<20))
	if err != nil {
		return nil, &ledger.InputError{Msg: "photo illisible"}
	}
	return s.Scan.Match(img, 6), nil
}
