package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"riftbound/internal/advice"
	"riftbound/internal/ledger"
)

type adviceJSON struct {
	Buy          []advice.Advice `json:"buy"`
	Sell         []advice.Advice `json:"sell"`
	Records      []advice.Record `json:"records"`
	FirstReading string          `json:"firstReading"` // "" without readings
	FullFrom     string          `json:"fullFrom"`     // from this day every signal has its 30 days of readings
	Fees         advice.Fees     `json:"fees"`
}

func (s *Server) advice(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx, day := r.Context(), s.day()
	var out adviceJSON
	var err error
	if out.Buy, out.Sell, err = advice.Open(ctx, s.DB, day); err != nil {
		return nil, err
	}
	if out.Records, err = advice.Records(ctx, s.DB, day); err != nil {
		return nil, err
	}
	if out.Fees, err = advice.LoadFees(ctx, s.DB); err != nil {
		return nil, err
	}
	var first sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT MIN(day) FROM price_point WHERE item_kind = 'card'`).Scan(&first); err != nil {
		return nil, err
	}
	if first.Valid {
		out.FirstReading = first.String[:10]
		t, _ := time.Parse("2006-01-02", out.FirstReading)
		out.FullFrom = t.AddDate(0, 0, 30).Format("2006-01-02")
	}
	return out, nil
}

func (s *Server) putFees(w http.ResponseWriter, r *http.Request) (any, error) {
	var in advice.Fees
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.BasisPoints < 0 || in.BasisPoints >= 10000 || in.FixedCents < 0 {
		return nil, fmt.Errorf("%w : frais impossibles", errBadRequest)
	}
	return map[string]bool{"ok": true}, advice.SaveFees(r.Context(), s.DB, in)
}

func (s *Server) metaFlags(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT c.riftbound_id, f.flagged_on FROM meta_flag f JOIN card c ON c.id = f.card_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, on string
		if err := rows.Scan(&k, &on); err != nil {
			return nil, err
		}
		out[k] = on
	}
	return out, rows.Err()
}

// putMetaFlag marks a card as rising in tournaments, from today: marking it again renews it.
func (s *Server) putMetaFlag(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO meta_flag (card_id, flagged_on, note)
		SELECT id, ?, NULLIF(?, '') FROM card WHERE riftbound_id = ?
		ON CONFLICT(card_id) DO UPDATE SET flagged_on = excluded.flagged_on, note = excluded.note`,
		s.day(), in.Note, strings.ToLower(r.PathValue("key")))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) deleteMetaFlag(w http.ResponseWriter, r *http.Request) (any, error) {
	_, err := s.DB.ExecContext(r.Context(), `DELETE FROM meta_flag WHERE card_id = (SELECT id FROM card WHERE riftbound_id = ?)`,
		strings.ToLower(r.PathValue("key")))
	return map[string]bool{"ok": true}, err
}

// putRotation sets the day a set leaves Standard, or forgets it (the set is then never advised).
func (s *Server) putRotation(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Date *string `json:"date"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	date := "" // erased: kept apart from NULL so the known days are never put back
	if in.Date != nil && *in.Date != "" {
		if _, err := time.Parse("2006-01-02", *in.Date); err != nil {
			return nil, fmt.Errorf("%w : date attendue au format AAAA-MM-JJ", errBadRequest)
		}
		date = *in.Date
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE card_set SET rotates_on = ? WHERE code = ?`, date, strings.ToUpper(r.PathValue("code")))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

// putResale says whether a line of the journal was bought to be sold again; it needs a price paid.
func (s *Server) putResale(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		ForResale bool `json:"forResale"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE purchase SET for_resale = ? WHERE kind = 'movement' AND ref_id = ?`, in.ForResale, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}
