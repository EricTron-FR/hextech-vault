package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"riftbound/internal/ledger"
	"riftbound/internal/valuation"
)

type finishJSON struct {
	ID      int64          `json:"id"`
	Finish  string         `json:"finish"`
	Price   *int           `json:"price"` // latest quote, cents
	Low     *int           `json:"low"`
	Prev    *int           `json:"prev"` // quote of the reading before
	Carried bool           `json:"carried"`
	Suspect bool           `json:"suspect"`
	Linked  bool           `json:"linked"`  // attached to a Cardmarket product
	Product *int           `json:"product"` // its idProduct there
	Manual  *int           `json:"manual"`
	Own     map[string]int `json:"own"` // language -> copies
}

type cardJSON struct {
	Key        string       `json:"key"`
	Set        string       `json:"set"`
	Number     string       `json:"number"`
	N          *int         `json:"n"`
	Name       string       `json:"name"`
	Type       string       `json:"type"`
	Supertype  string       `json:"supertype"`
	Rarity     string       `json:"rarity"`
	Domains    []string     `json:"domains"`
	Energy     *int         `json:"energy"`
	Might      *int         `json:"might"`
	Power      *int         `json:"power"`
	Variant    string       `json:"variant"`
	Base       bool         `json:"base"`
	BaseFinish string       `json:"baseFinish"`
	Off        bool         `json:"off"`
	Img        string       `json:"img"`
	Thumb      string       `json:"thumb"`
	Finishes   []finishJSON `json:"finishes"`
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// catalog returns every card with its finishes, quotes and stock: the client
// derives the binder, the search, the wishlist and the trade list from it.
func (s *Server) catalog(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	var priceDay, prevDay sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT MAX(day) FROM price_point`).Scan(&priceDay); err != nil {
		return nil, err
	}
	// The change of a card is told like the change of the total: against the close of the day
	// before, or against the first reading when the prices start on that very day.
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(CASE WHEN day < substr(?1, 1, 10) THEN day END), MIN(day))
		FROM price_point WHERE day < ?1`, priceDay.String).Scan(&prevDay); err != nil {
		return nil, err
	}

	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.riftbound_id, s.code, c.collector_number, c.number_int, c.name,
		COALESCE(c.type,''), COALESCE(c.supertype,''), COALESCE(c.rarity,''), COALESCE(c.domains,'[]'), c.energy, c.might, c.power,
		COALESCE(c.variant,''), c.is_base, COALESCE(c.base_finish,''), c.off_catalogue, COALESCE(c.image_path,'')
		FROM card c JOIN card_set s ON s.id = c.set_id
		ORDER BY s.id, c.number_int IS NULL, c.number_int, c.collector_number, c.riftbound_id`)
	if err != nil {
		return nil, err
	}
	cards := []*cardJSON{}
	byID := map[int64]*cardJSON{}
	for rows.Next() {
		c := &cardJSON{Finishes: []finishJSON{}}
		var id int64
		var n, energy, might, power sql.NullInt64
		var domains, image string
		if err := rows.Scan(&id, &c.Key, &c.Set, &c.Number, &n, &c.Name, &c.Type, &c.Supertype, &c.Rarity, &domains,
			&energy, &might, &power, &c.Variant, &c.Base, &c.BaseFinish, &c.Off, &image); err != nil {
			rows.Close()
			return nil, err
		}
		c.N, c.Energy, c.Might, c.Power = intPtr(n), intPtr(energy), intPtr(might), intPtr(power)
		json.Unmarshal([]byte(domains), &c.Domains)
		if c.Domains == nil {
			c.Domains = []string{}
		}
		if image != "" {
			c.Img = "/" + image
			base := path.Base(image)
			c.Thumb = "/images/thumb/" + strings.TrimSuffix(base, path.Ext(base)) + ".webp"
			if path.Ext(base) == ".jpg" { // a photo of an off-catalogue card keeps its format
				c.Thumb = "/images/thumb/" + base
			}
		}
		cards = append(cards, c)
		byID[id] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.DB.QueryContext(ctx, `SELECT cf.id, cf.card_id, cf.finish, cf.cardmarket_id, cf.manual_cents,
		p.price_cents, p.low_cents, COALESCE(p.carried,0), COALESCE(p.suspect,0), b.price_cents
		FROM card_finish cf
		LEFT JOIN price_point p ON cf.cardmarket_id IS NOT NULL AND p.item_kind = 'card' AND p.item_id = cf.id
		     AND p.source = 'cardmarket' AND p.day = ?
		LEFT JOIN price_point b ON cf.cardmarket_id IS NOT NULL AND b.item_kind = 'card' AND b.item_id = cf.id
		     AND b.source = 'cardmarket' AND b.day = ?
		ORDER BY cf.card_id, cf.finish DESC`, priceDay.String, prevDay.String)
	if err != nil {
		return nil, err
	}
	type slot struct {
		card *cardJSON
		idx  int
	}
	where := map[int64]slot{}
	for rows.Next() {
		var f finishJSON
		var cardID int64
		var product, manual, price, low, prev sql.NullInt64
		if err := rows.Scan(&f.ID, &cardID, &f.Finish, &product, &manual, &price, &low, &f.Carried, &f.Suspect, &prev); err != nil {
			rows.Close()
			return nil, err
		}
		f.Linked, f.Product = product.Valid, intPtr(product)
		f.Manual, f.Price, f.Low, f.Prev = intPtr(manual), intPtr(price), intPtr(low), intPtr(prev)
		if f.Price == nil && f.Manual != nil {
			f.Price, f.Low = f.Manual, f.Manual
		}
		if f.Low == nil {
			f.Low = f.Price
		}
		f.Own = map[string]int{}
		if c := byID[cardID]; c != nil {
			c.Finishes = append(c.Finishes, f)
			where[f.ID] = slot{c, len(c.Finishes) - 1}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.DB.QueryContext(ctx, `SELECT card_finish_id, lang, qty FROM holding`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var lang string
		var qty int
		if err := rows.Scan(&id, &lang, &qty); err != nil {
			return nil, err
		}
		if sl, ok := where[id]; ok {
			sl.card.Finishes[sl.idx].Own[lang] = qty
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	present(cards)
	return map[string]any{"day": s.day(), "priceDay": priceDay.String, "prevDay": prevDay.String, "cards": cards}, nil
}

type setJSON struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	ReleasedOn     string `json:"releasedOn"`
	RotatesOn      string `json:"rotatesOn"` // "" = unknown: never advised
	BaseSize       *int   `json:"baseSize"`
	Hidden         bool   `json:"hidden"`
	BaseOwned      int    `json:"baseOwned"`
	Total          int    `json:"total"`
	OwnedDistinct  int    `json:"ownedDistinct"`
	ExtraOwned     int    `json:"extraOwned"`
	ExtraTotal     int    `json:"extraTotal"`
	OwnedCents     int    `json:"ownedCents"`
	RemainingCents int    `json:"remainingCents"`
	FullsetCents   int    `json:"fullsetCents"`
	Market1        int    `json:"market1"`
	Market30       int    `json:"market30"`
	Index          []int  `json:"index"` // price of the full set, last readings, oldest first
}

func (s *Server) sets(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	if err := valuation.Snapshot(ctx, s.DB, s.day()); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT o.code, o.name, COALESCE(cs.released_on,''), COALESCE(cs.rotates_on,''), o.base_size, cs.hidden,
		o.base_owned, o.extra_owned, o.extra_total, o.fullset_cents, o.remaining_cents, o.owned_cents,
		(SELECT COUNT(*) FROM card c WHERE c.set_id = o.set_id),
		(SELECT COUNT(*) FROM card_status st WHERE st.set_id = o.set_id AND st.owned_qty > 0)
		FROM set_overview o JOIN card_set cs ON cs.id = o.set_id
		ORDER BY cs.base_size IS NULL, cs.released_on IS NULL, cs.released_on, o.code`)
	if err != nil {
		return nil, err
	}
	out := []*setJSON{}
	for rows.Next() {
		v := &setJSON{Index: []int{}}
		var size sql.NullInt64
		if err := rows.Scan(&v.Code, &v.Name, &v.ReleasedOn, &v.RotatesOn, &size, &v.Hidden, &v.BaseOwned, &v.ExtraOwned, &v.ExtraTotal,
			&v.FullsetCents, &v.RemainingCents, &v.OwnedCents, &v.Total, &v.OwnedDistinct); err != nil {
			rows.Close()
			return nil, err
		}
		v.BaseSize = intPtr(size)
		out = append(out, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, v := range out {
		h, err := valuation.History(ctx, s.DB, v.Code, 30)
		if err != nil {
			return nil, err
		}
		for i, p := range h {
			v.Index = append(v.Index, p.Fullset)
			v.Market30 += p.Market
			if i == len(h)-1 {
				v.Market1 = p.Market
			}
		}
	}
	return out, nil
}

func (s *Server) patchSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Hidden bool }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE card_set SET hidden = ? WHERE code = ? COLLATE NOCASE`, in.Hidden, r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

type quotePoint struct {
	Day     string `json:"day"`
	Finish  string `json:"finish"`
	Price   int    `json:"price"`
	Low     *int   `json:"low"`
	Carried bool   `json:"carried"`
	Suspect bool   `json:"suspect"`
}

// card returns what the inspector adds to the catalogue line: the journal and the price history.
func (s *Server) card(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	key := strings.ToLower(r.PathValue("key"))
	var id int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM card WHERE riftbound_id = ?`, key).Scan(&id); err != nil {
		return nil, err
	}
	moves, err := ledger.List(ctx, s.DB, 200, key)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.day, cf.finish, p.price_cents, p.low_cents, p.carried, p.suspect
		FROM price_point p JOIN card_finish cf ON cf.id = p.item_id
		WHERE p.item_kind = 'card' AND p.source = 'cardmarket' AND cf.card_id = ? ORDER BY p.day`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []quotePoint{}
	for rows.Next() {
		var q quotePoint
		var low sql.NullInt64
		if err := rows.Scan(&q.Day, &q.Finish, &q.Price, &low, &q.Carried, &q.Suspect); err != nil {
			return nil, err
		}
		q.Low = intPtr(low)
		history = append(history, q)
	}
	return map[string]any{"movements": moves, "history": history}, rows.Err()
}

// createCard adds a card the catalogue does not list (regional box cards and the like), with a hand-entered quote.
func (s *Server) createCard(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Set, Number, Name, Rarity, Type, Finish string
		ManualCents                             *int
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Set, in.Number, in.Name = strings.ToUpper(strings.TrimSpace(in.Set)), strings.TrimSpace(in.Number), strings.TrimSpace(in.Name)
	if in.Finish == "" {
		in.Finish = "normal"
	}
	if in.Set == "" || in.Number == "" || in.Name == "" || (in.Finish != "normal" && in.Finish != "foil") {
		return nil, &ledger.InputError{Msg: "set, numéro, nom et finition (normal ou foil) sont requis"}
	}
	if in.ManualCents != nil && *in.ManualCents < 0 {
		return nil, &ledger.InputError{Msg: "cote négative"}
	}
	key := "x-" + strings.ToLower(in.Set) + "-" + strings.ToLower(in.Number)
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO card_set (code, name) VALUES (?, ?) ON CONFLICT(code) DO NOTHING`, in.Set, in.Set); err != nil {
		return nil, err
	}
	res, err := tx.Exec(`INSERT INTO card (riftbound_id, set_id, collector_number, name, type, rarity, domains, off_catalogue,
		variant, base_finish, source, updated_on)
		SELECT ?, id, ?, ?, NULLIF(?, ''), NULLIF(?, ''), '[]', 1, 'Hors catalogue', ?, 'manual', ? FROM card_set WHERE code = ?
		ON CONFLICT(riftbound_id) DO NOTHING`, key, in.Number, in.Name, in.Type, in.Rarity, in.Finish, s.day(), in.Set)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, &ledger.InputError{Msg: "cette carte hors catalogue existe déjà : " + key}
	}
	cardID, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO card_finish (card_id, finish, manual_cents) VALUES (?, ?, ?)`, cardID, in.Finish, in.ManualCents); err != nil {
		return nil, err
	}
	return map[string]string{"key": key}, tx.Commit()
}

func (s *Server) manualPrice(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct{ Cents *int }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Cents != nil && *in.Cents < 0 {
		return nil, &ledger.InputError{Msg: "cote négative"}
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE card_finish SET manual_cents = ? WHERE id = ?`, in.Cents, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ledger.ErrNotFound
	}
	return map[string]bool{"ok": true}, nil
}

var plainName = regexp.MustCompile(`^[a-z0-9-]+$`)

// cardImage stores the photo of an off-catalogue card: the full picture, then its thumbnail.
// The browser shrinks both to JPEG before sending.
func (s *Server) cardImage(w http.ResponseWriter, r *http.Request) (any, error) {
	key := strings.ToLower(r.PathValue("key"))
	kind := r.URL.Query().Get("kind")
	if kind != "full" && kind != "thumb" {
		return nil, &ledger.InputError{Msg: "kind attendu : full ou thumb"}
	}
	var off bool
	err := s.DB.QueryRowContext(r.Context(), `SELECT off_catalogue FROM card WHERE riftbound_id = ?`, key).Scan(&off)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ledger.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !off || !plainName.MatchString(key) {
		return nil, &ledger.InputError{Msg: "seule une carte hors catalogue reçoit une photo"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 3<<20))
	if err != nil {
		return nil, &ledger.InputError{Msg: "photo trop lourde (3 Mo au plus)"}
	}
	if http.DetectContentType(body) != "image/jpeg" {
		return nil, &ledger.InputError{Msg: "photo attendue au format JPEG"}
	}
	dir := filepath.Join(s.DataDir, "images")
	if kind == "thumb" {
		dir = filepath.Join(dir, "thumb")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, key+".jpg"), body, 0o644); err != nil {
		return nil, err
	}
	if kind == "full" {
		if _, err := s.DB.ExecContext(r.Context(), `UPDATE card SET image_path = ? WHERE riftbound_id = ?`, "images/"+key+".jpg", key); err != nil {
			return nil, err
		}
	}
	return map[string]any{"ok": true}, nil
}

// present mends what the sources leave odd about a few cards. A printing known from its Chinese
// release alone but sold on Cardmarket (the foil runes of a bundle) is a promo like the others.
// A printing without a picture shows the one of the plain card with its number: same art.
func present(cards []*cardJSON) {
	plain := map[string]*cardJSON{}
	for _, c := range cards {
		if c.Key == strings.ToLower(c.Set+"-"+c.Number) {
			plain[c.Key] = c
		}
	}
	for _, c := range cards {
		if c.Variant == "Promo (Chinese)" {
			for _, f := range c.Finishes {
				if f.Linked {
					c.Variant = "Promo"
					break
				}
			}
		}
		if p := plain[strings.ToLower(c.Set+"-"+c.Number)]; c.Img == "" && !c.Off && p != nil && p != c {
			c.Img, c.Thumb = p.Img, p.Thumb
		}
	}
}
