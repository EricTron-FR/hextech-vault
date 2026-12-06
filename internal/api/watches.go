package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"riftbound/internal/alerts"
	"riftbound/internal/ledger"
)

// watchJSON is the price from which the owner wants to hear about a card they own.
type watchJSON struct {
	Key        string `json:"key"`
	MinCents   int    `json:"minCents"`
	AlertCents *int   `json:"alertCents"`
	AlertOn    string `json:"alertOn"`
	AlertSeen  bool   `json:"alertSeen"`
}

func (s *Server) watches(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT c.riftbound_id, w.min_cents, w.alerted_cents, COALESCE(w.alerted_on,''), w.alert_seen
		FROM price_watch w JOIN card c ON c.id = w.card_id ORDER BY c.riftbound_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []watchJSON{}
	for rows.Next() {
		var v watchJSON
		if err := rows.Scan(&v.Key, &v.MinCents, &v.AlertCents, &v.AlertOn, &v.AlertSeen); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// putWatch sets the price of a card, or removes the watch when the price is empty.
func (s *Server) putWatch(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		MinCents *int `json:"minCents"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	key := strings.ToLower(r.PathValue("key"))
	if in.MinCents == nil || *in.MinCents <= 0 {
		_, err := s.DB.ExecContext(r.Context(), `DELETE FROM price_watch WHERE card_id = (SELECT id FROM card WHERE riftbound_id = ?)`, key)
		return map[string]bool{"ok": true}, err
	}
	// A new price starts a new watch: what was told for the old one no longer counts.
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO price_watch (card_id, min_cents)
		SELECT id, ? FROM card WHERE riftbound_id = ?
		ON CONFLICT(card_id) DO UPDATE SET
			alerted_cents = CASE WHEN min_cents = excluded.min_cents THEN alerted_cents END, min_cents = excluded.min_cents`,
		*in.MinCents, key)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	// A price the card already has is told now rather than at the next reading.
	if _, err := alerts.RaiseHigh(r.Context(), s.DB, s.day()); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) watchesSeen(w http.ResponseWriter, r *http.Request) (any, error) {
	return map[string]bool{"ok": true}, alerts.SeenHigh(r.Context(), s.DB)
}

// backup sends a consistent copy of the database as it is now, to keep somewhere else than the Raspberry.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) (any, error) {
	dir, err := os.MkdirTemp("", "riftbound-backup-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "copy.db")
	if _, err := s.DB.ExecContext(r.Context(), `VACUUM INTO ?`, path); err != nil {
		return nil, fmt.Errorf("sauvegarde: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		w.Header().Set("Content-Length", fmt.Sprint(st.Size()))
	}
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="riftbound-`+s.day()+`.db"`)
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, f)
	return nil, nil
}

// drafts are the lists being built on a phone (a scanning session, a booster, a trade). They are
// kept here too, so that a browser that forgets its own storage does not lose an hour of scanning.
var drafts = map[string]bool{"scan": true, "booster": true, "tradeGive": true, "tradeGet": true}

func (s *Server) draft(w http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if !drafts[name] {
		return nil, ledger.ErrNotFound
	}
	var value string
	err := s.DB.QueryRowContext(r.Context(), `SELECT value FROM setting WHERE key = ?`, "draft:"+name).Scan(&value)
	if err != nil {
		value = "null"
	}
	return map[string]json.RawMessage{"value": json.RawMessage(value)}, nil
}

func (s *Server) putDraft(w http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if !drafts[name] {
		return nil, ledger.ErrNotFound
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil || !json.Valid(raw) {
		return nil, errBadRequest
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, errBadRequest
	}
	_, err = s.DB.ExecContext(r.Context(), `INSERT INTO setting (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, "draft:"+name, compact.String())
	return map[string]bool{"ok": true}, err
}
