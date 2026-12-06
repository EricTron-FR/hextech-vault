package api

import "net/http"

type cardText struct {
	Name   string `json:"name"`
	Rules  string `json:"rules,omitempty"`
	Effect string `json:"effect,omitempty"`
}

// texts gives what every card says in each language kept: card name → language → text. One
// answer for the whole catalogue, so that a phone away from home still has all of it.
func (s *Server) texts(w http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT card_name, lang, printed_name, rules, effect FROM card_text ORDER BY card_name, lang`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]cardText{}
	for rows.Next() {
		var card, lang string
		var t cardText
		if err := rows.Scan(&card, &lang, &t.Name, &t.Rules, &t.Effect); err != nil {
			return nil, err
		}
		if out[card] == nil {
			out[card] = map[string]cardText{}
		}
		out[card][lang] = t
	}
	return out, rows.Err()
}
