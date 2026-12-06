package api

import (
	"net/http"
	"strings"

	"riftbound/internal/ledger"
)

// ---- binders (named, ordered choices of cards; they hold no stock)

type binderJSON struct {
	ID    int64    `json:"id"`
	Name  string   `json:"name"`
	Cards []string `json:"cards"` // card keys, in pocket order
	Cols  int      `json:"cols"`  // pockets across a page
	Rows  int      `json:"rows"`  // and down; 0 in a save = unchanged
}

// maxSide is the widest and tallest page accepted: beyond it a card is too small to tell.
const maxSide = 8

func (s *Server) binders(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, cols, rows FROM binder ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	out := []*binderJSON{}
	byID := map[int64]*binderJSON{}
	for rows.Next() {
		b := &binderJSON{Cards: []string{}}
		if err := rows.Scan(&b.ID, &b.Name, &b.Cols, &b.Rows); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, b)
		byID[b.ID] = b
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT bc.binder_id, c.riftbound_id FROM binder_card bc JOIN card c ON c.id = bc.card_id ORDER BY bc.binder_id, bc.pos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		if b := byID[id]; b != nil {
			b.Cards = append(b.Cards, key)
		}
	}
	return out, rows.Err()
}

func (s *Server) createBinder(w http.ResponseWriter, r *http.Request) (any, error) {
	var in binderJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Nouveau classeur"
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO binder (name) VALUES (?)`, strings.TrimSpace(in.Name))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return map[string]int64{"id": id}, nil
}

// saveBinder replaces the name and the whole list of cards. A card listed twice keeps its first pocket.
func (s *Server) saveBinder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in binderJSON
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &ledger.InputError{Msg: "le classeur doit avoir un nom"}
	}
	if in.Cols < 0 || in.Rows < 0 || in.Cols > maxSide || in.Rows > maxSide || (in.Cols == 0) != (in.Rows == 0) {
		return nil, &ledger.InputError{Msg: "une page fait de 1 à 8 pochettes de large et de haut"}
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE binder SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	if in.Cols > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE binder SET cols = ?, rows = ? WHERE id = ?`, in.Cols, in.Rows, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM binder_card WHERE binder_id = ?`, id); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	pos := 0
	for _, key := range in.Cards {
		key = strings.ToLower(key)
		if seen[key] {
			continue
		}
		seen[key] = true
		res, err := tx.ExecContext(ctx, `INSERT INTO binder_card (binder_id, card_id, pos) SELECT ?, id, ? FROM card WHERE riftbound_id = ?`, id, pos, key)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, &ledger.InputError{Msg: "carte inconnue : " + key}
		}
		pos++
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]int64{"id": id}, nil
}

func (s *Server) deleteBinder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(r.Context(), `DELETE FROM binder WHERE id = ?`, id)
	return map[string]bool{"ok": true}, err
}
