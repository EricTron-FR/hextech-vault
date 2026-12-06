package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"riftbound/internal/ledger"
)

// ---- versions: a deck's list set aside, to compare with or come back to

type versionJSON struct {
	ID      int64          `json:"id"`
	DeckID  int64          `json:"deckId"`
	SavedAt string         `json:"savedAt"`
	Label   string         `json:"label"`
	Legend  string         `json:"legend"`
	Cards   []deckCardJSON `json:"cards"`
}

func (s *Server) deckVersions(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, deck_id, saved_at, label, legend, cards FROM deck_version ORDER BY saved_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []versionJSON{}
	for rows.Next() {
		var v versionJSON
		var cards string
		if err := rows.Scan(&v.ID, &v.DeckID, &v.SavedAt, &v.Label, &v.Legend, &cards); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(cards), &v.Cards); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// keepVersion sets the deck aside as the server holds it now.
func (s *Server) keepVersion(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Label string `json:"label"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var legend string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(c.riftbound_id,'') FROM deck d LEFT JOIN card c ON c.id = d.legend WHERE d.id = ?`, id).Scan(&legend); err != nil {
		return nil, ledger.ErrNotFound
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.riftbound_id, dc.zone, dc.qty FROM deck_card dc JOIN card c ON c.id = dc.card_id WHERE dc.deck_id = ? ORDER BY dc.zone, c.name`, id)
	if err != nil {
		return nil, err
	}
	cards := []deckCardJSON{}
	for rows.Next() {
		var c deckCardJSON
		if err := rows.Scan(&c.Key, &c.Zone, &c.Qty); err != nil {
			rows.Close()
			return nil, err
		}
		cards = append(cards, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	list, _ := json.Marshal(cards)
	now := time_(s).In(paris).Format("2006-01-02T15:04")
	res, err := tx.ExecContext(ctx, `INSERT INTO deck_version (deck_id, saved_at, label, legend, cards) VALUES (?, ?, ?, ?, ?)`, id, now, strings.TrimSpace(in.Label), legend, string(list))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	vid, _ := res.LastInsertId()
	return map[string]int64{"id": vid}, nil
}

func (s *Server) dropVersion(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM deck_version WHERE id = ?`, id)
	return map[string]bool{"ok": true}, err
}

// ---- reserve plans: what comes in and what goes out against a given opponent

type swapJSON struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

type planJSON struct {
	DeckID   int64      `json:"deckId"`
	Opponent string     `json:"opponent"`
	Ins      []swapJSON `json:"ins"`
	Outs     []swapJSON `json:"outs"`
	Note     string     `json:"note"`
}

func (s *Server) deckPlans(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT deck_id, opponent, ins, outs, note FROM deck_plan ORDER BY deck_id, opponent`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []planJSON{}
	for rows.Next() {
		var p planJSON
		var ins, outs string
		if err := rows.Scan(&p.DeckID, &p.Opponent, &ins, &outs, &p.Note); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(ins), &p.Ins) != nil || json.Unmarshal([]byte(outs), &p.Outs) != nil {
			p.Ins, p.Outs = nil, nil
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func cleanSwaps(list []swapJSON) ([]swapJSON, error) {
	out := []swapJSON{}
	for _, x := range list {
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" || x.Qty <= 0 || x.Qty > 40 {
			return nil, &ledger.InputError{Msg: "ligne de plan invalide"}
		}
		out = append(out, x)
	}
	return out, nil
}

func (s *Server) putPlan(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in planJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Opponent = strings.TrimSpace(in.Opponent)
	if in.Opponent == "" {
		return nil, &ledger.InputError{Msg: "contre qui ? il faut le nom de l'adversaire"}
	}
	ins, err := cleanSwaps(in.Ins)
	if err != nil {
		return nil, err
	}
	outs, err := cleanSwaps(in.Outs)
	if err != nil {
		return nil, err
	}
	a, _ := json.Marshal(ins)
	b, _ := json.Marshal(outs)
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO deck_plan (deck_id, opponent, ins, outs, note)
		SELECT id, ?, ?, ?, ? FROM deck WHERE id = ?
		ON CONFLICT (deck_id, opponent) DO UPDATE SET ins = excluded.ins, outs = excluded.outs, note = excluded.note`,
		in.Opponent, string(a), string(b), strings.TrimSpace(in.Note), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) dropPlan(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM deck_plan WHERE deck_id = ? AND opponent = ?`, id, r.URL.Query().Get("opponent"))
	return map[string]bool{"ok": true}, err
}

// ---- matches played

type gameJSON struct {
	ID       int64  `json:"id"`
	DeckID   *int64 `json:"deckId"`
	DeckName string `json:"deckName"`
	PlayedOn string `json:"playedOn"`
	Opponent string `json:"opponent"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
	First    string `json:"first"`
	Event    string `json:"event"`
	Note     string `json:"note"`
}

func (s *Server) games(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, deck_id, deck_name, played_on, opponent, wins, losses, first, event, note FROM game ORDER BY played_on DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []gameJSON{}
	for rows.Next() {
		var g gameJSON
		if err := rows.Scan(&g.ID, &g.DeckID, &g.DeckName, &g.PlayedOn, &g.Opponent, &g.Wins, &g.Losses, &g.First, &g.Event, &g.Note); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// readGame checks a match and gives it the name of its deck and a day.
func (s *Server) readGame(r *http.Request) (gameJSON, error) {
	var g gameJSON
	if err := decode(r, &g); err != nil {
		return g, err
	}
	if g.Wins < 0 || g.Losses < 0 || g.Wins > 9 || g.Losses > 9 {
		return g, &ledger.InputError{Msg: "score invalide"}
	}
	if g.First != "" && g.First != "me" && g.First != "them" {
		return g, &ledger.InputError{Msg: "qui a commencé : moi, l'adversaire, ou rien"}
	}
	if g.PlayedOn == "" {
		g.PlayedOn = s.day()
	}
	if _, err := parseDay(g.PlayedOn); err != nil {
		return g, &ledger.InputError{Msg: "date invalide"}
	}
	if g.DeckID != nil {
		if err := s.DB.QueryRowContext(r.Context(), `SELECT name FROM deck WHERE id = ?`, *g.DeckID).Scan(&g.DeckName); err != nil {
			return g, &ledger.InputError{Msg: "deck inconnu"}
		}
	}
	g.DeckName, g.Opponent, g.Event, g.Note = strings.TrimSpace(g.DeckName), strings.TrimSpace(g.Opponent), strings.TrimSpace(g.Event), strings.TrimSpace(g.Note)
	if g.DeckName == "" {
		return g, &ledger.InputError{Msg: "avec quel deck ?"}
	}
	return g, nil
}

func (s *Server) addGame(w http.ResponseWriter, r *http.Request) (any, error) {
	g, err := s.readGame(r)
	if err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO game (deck_id, deck_name, played_on, opponent, wins, losses, first, event, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.DeckID, g.DeckName, g.PlayedOn, g.Opponent, g.Wins, g.Losses, g.First, g.Event, g.Note)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return map[string]int64{"id": id}, nil
}

func (s *Server) saveGame(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	g, err := s.readGame(r)
	if err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE game SET deck_id = ?, deck_name = ?, played_on = ?, opponent = ?, wins = ?, losses = ?, first = ?, event = ?, note = ? WHERE id = ?`,
		g.DeckID, g.DeckName, g.PlayedOn, g.Opponent, g.Wins, g.Losses, g.First, g.Event, g.Note, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) dropGame(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM game WHERE id = ?`, id)
	return map[string]bool{"ok": true}, err
}

// ---- cards banned from constructed tournaments, by name

func (s *Server) bans(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT card_name, banned_on, reason FROM card_ban ORDER BY card_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type ban struct {
		Since  string `json:"since"`
		Reason string `json:"reason"`
	}
	out := map[string]ban{}
	for rows.Next() {
		var name string
		var b ban
		if err := rows.Scan(&name, &b.Since, &b.Reason); err != nil {
			return nil, err
		}
		out[name] = b
	}
	return out, rows.Err()
}
