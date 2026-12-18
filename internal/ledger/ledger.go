// Package ledger is the journal of the collection: every copy that comes in
// or goes out is one dated line, and the stock is the sum of those lines.
// Nothing is ever edited or deleted; undoing writes the inverse line.
package ledger

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrNotFound      = errors.New("introuvable")
	ErrInsufficient  = errors.New("pas assez d'exemplaires en stock")
	ErrAlreadyUndone = errors.New("déjà annulé")
)

// InputError is a request the user can fix: unknown card, missing finish, bad syntax.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func bad(format string, args ...any) error { return &InputError{Msg: fmt.Sprintf(format, args...)} }

var langs = map[string]bool{"EN": true, "FR": true, "ZH": true}

// Input describes one entry (Qty > 0) or removal (Qty < 0).
type Input struct {
	Key    string // card key, "ogn-001"
	Finish string // "" = the card's reference finish
	Lang   string // "" = EN
	Qty    int
	Origin string
	Note   string
	Batch  string
}

// Movement is one line of the journal, with what the screens show next to it.
type Movement struct {
	ID         int64  `json:"id"`
	Key        string `json:"key"`
	Set        string `json:"set"`
	Number     string `json:"number"`
	Name       string `json:"name"`
	Finish     string `json:"finish"`
	Lang       string `json:"lang"`
	Qty        int    `json:"qty"`
	Day        string `json:"day"`
	CreatedAt  string `json:"createdAt"`
	Origin     string `json:"origin"`
	Note       string `json:"note"`
	Batch      string `json:"batch"`
	Reverses   *int64 `json:"reverses"`
	Undone     bool   `json:"undone"`
	PriceCents *int   `json:"priceCents"`
	PaidCents  *int   `json:"paidCents"`     // paid for the whole line, when the owner said so
	ForResale  bool   `json:"forResale"`     // bought to be sold again
	Received   *int   `json:"receivedCents"` // what a sale brought, for the whole line
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Add writes one line and returns it.
func Add(ctx context.Context, db *sql.DB, in Input, day string) (Movement, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Movement{}, err
	}
	defer tx.Rollback()
	id, err := AddTx(ctx, tx, in, day)
	if err != nil {
		return Movement{}, err
	}
	if err := tx.Commit(); err != nil {
		return Movement{}, err
	}
	return get(ctx, db, id)
}

// AddTx is Add inside a transaction the caller owns.
func AddTx(ctx context.Context, tx *sql.Tx, in Input, day string) (int64, error) {
	if in.Qty == 0 {
		return 0, bad("quantité nulle")
	}
	if in.Lang == "" {
		in.Lang = "EN"
	}
	if !langs[in.Lang] {
		return 0, bad("langue inconnue : %s (EN, FR ou ZH)", in.Lang)
	}
	var cardID int64
	var baseFinish sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, base_finish FROM card WHERE riftbound_id = ?`, strings.ToLower(in.Key)).Scan(&cardID, &baseFinish)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, bad("carte inconnue : %s", in.Key)
	} else if err != nil {
		return 0, err
	}
	finish := in.Finish
	if finish == "" {
		finish = baseFinish.String
	}
	var cf int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM card_finish WHERE card_id = ? AND (finish = ? OR ? = '') ORDER BY finish DESC LIMIT 1`,
		cardID, finish, finish).Scan(&cf)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, bad("%s n'existe pas en %s", in.Key, finishLabel(finish))
	} else if err != nil {
		return 0, err
	}
	return insert(ctx, tx, cf, in.Lang, in.Qty, day, in.Origin, in.Note, in.Batch, nil)
}

func finishLabel(f string) string {
	if f == "normal" {
		return "non-foil"
	}
	return f
}

func insert(ctx context.Context, tx *sql.Tx, cf int64, lang string, qty int, day, origin, note, batch string, reverses *int64) (int64, error) {
	if qty < 0 {
		var have int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(qty),0) FROM movement WHERE card_finish_id = ? AND lang = ?`, cf, lang).Scan(&have); err != nil {
			return 0, err
		}
		if have+qty < 0 {
			return 0, ErrInsufficient
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO movement (card_finish_id, lang, moved_on, qty, origin, note, batch, reverses)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?)`, cf, lang, day, qty, origin, note, batch, reverses)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Undo reverses a line, or its whole batch when it belongs to one, and returns the inverse lines.
func Undo(ctx context.Context, db *sql.DB, id int64, day string) ([]Movement, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var batch sql.NullString
	var reverses sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT batch, reverses FROM movement WHERE id = ?`, id).Scan(&batch, &reverses)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if reverses.Valid {
		return nil, ErrAlreadyUndone // an undo is not undone: add the copies again instead
	}
	where, arg := `m.id = ?`, any(id)
	if batch.Valid {
		where, arg = `m.batch = ? AND m.reverses IS NULL`, any(batch.String)
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.card_finish_id, m.lang, m.qty,
		EXISTS (SELECT 1 FROM movement r WHERE r.reverses = m.id) FROM movement m WHERE `+where+` ORDER BY m.id`, arg)
	if err != nil {
		return nil, err
	}
	type line struct {
		id, cf int64
		lang   string
		qty    int
		undone bool
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.cf, &l.lang, &l.qty, &l.undone); err != nil {
			rows.Close()
			return nil, err
		}
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []int64
	for _, l := range lines {
		if l.undone {
			continue
		}
		target := l.id
		newID, err := insert(ctx, tx, l.cf, l.lang, -l.qty, day, "annulation", "", "", &target)
		if err != nil {
			return nil, err
		}
		ids = append(ids, newID)
	}
	if len(ids) == 0 {
		return nil, ErrAlreadyUndone
	}
	// Undoing the opening of a box takes its cards out: the box is sealed again.
	if m := boxBatch.FindStringSubmatch(batch.String); m != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE product_holding SET state = 'sealed', opened_on = NULL WHERE id = ?`, m[1]); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	out := make([]Movement, 0, len(ids))
	for _, id := range ids {
		m, err := get(ctx, db, id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// NewBatch returns an identifier shared by the lines of one bulk operation.
func NewBatch() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// FillSet adds one copy, in its reference finish, of every base card of the set
// that is not owned yet in any finish or language.
func FillSet(ctx context.Context, db *sql.DB, code, lang, day string) (added int, batch string, err error) {
	if lang == "" {
		lang = "EN"
	}
	if !langs[lang] {
		return 0, "", bad("langue inconnue : %s (EN, FR ou ZH)", lang)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	var setID int64
	var size sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT id, base_size FROM card_set WHERE code = ? COLLATE NOCASE`, code).Scan(&setID, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	} else if err != nil {
		return 0, "", err
	}
	if !size.Valid {
		return 0, "", bad("%s n'a pas de set de base numéroté", strings.ToUpper(code))
	}
	rows, err := tx.QueryContext(ctx, `SELECT cf.id FROM card c
		JOIN card_finish cf ON cf.card_id = c.id AND cf.finish = c.base_finish
		WHERE c.set_id = ? AND c.is_base = 1
		  AND NOT EXISTS (SELECT 1 FROM holding h JOIN card_finish o ON o.id = h.card_finish_id WHERE o.card_id = c.id)
		ORDER BY c.number_int`, setID)
	if err != nil {
		return 0, "", err
	}
	var finishes []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, "", err
		}
		finishes = append(finishes, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, "", err
	}
	if len(finishes) == 0 {
		return 0, "", nil
	}
	batch = NewBatch()
	for _, cf := range finishes {
		if _, err := insert(ctx, tx, cf, lang, 1, day, "full-set", "", batch, nil); err != nil {
			return 0, "", err
		}
	}
	return len(finishes), batch, tx.Commit()
}

// Quick is a parsed quick-entry line.
type Quick struct {
	Set    string // upper case
	Number string // as printed, digits padded to three: "027", "007a", "303*", "t02"
	Finish string // "" = reference finish
	Lang   string // "" = the caller's default
	Qty    int
	// Variant is the end of the card key for printings outside the plain numbering: "-promo", "-promo-metal".
	Variant string
}

var variantWords = map[string]bool{"promo": true, "metal": true, "deluxe": true, "summoner": true, "champion": true, "judge": true}

var (
	quickNum   = `(\d{1,3}[a-z]?\*?|[a-z]\d{1,3}[a-z]?)`
	quickApart = regexp.MustCompile(`^([a-z][a-z0-9]{1,5})[\s-]+` + quickNum + `$`)
	quickGlued = regexp.MustCompile(`^([a-z]{2,6})(\d{1,3}[a-z]?\*?)$`)
	quickQty   = regexp.MustCompile(`^(?:x(\d{1,3})|(-?\d{1,3}))$`)
	digits     = regexp.MustCompile(`^(\d+)(.*)$`)
)

var (
	lettered = regexp.MustCompile(`^([a-z])(\d+)(.*)$`)
	boxBatch = regexp.MustCompile(`^coffret-(\d+)$`)
)

// ParseQuick reads "ven 27", "ogn 7a f", "unl t02 n fr x3", "rad 5 -1".
// After the set and number, in any order: f/foil or n/normal, en/fr/zh, x3 or a bare (possibly negative) count.
func ParseQuick(text string) (Quick, error) {
	f := strings.Fields(strings.ToLower(text))
	if len(f) == 0 {
		return Quick{}, bad("saisie vide")
	}
	// The set and the number may be glued ("ven27", "ven-027") or apart ("ven 27").
	head, rest := strings.Replace(f[0], "-", " ", 1), f[1:]
	m := quickApart.FindStringSubmatch(head)
	if m == nil {
		m = quickGlued.FindStringSubmatch(head) // before joining: "ven27 x3" is VEN 027 three times, not set VEN27
	}
	if m == nil && len(rest) > 0 {
		if m = quickApart.FindStringSubmatch(head + " " + rest[0]); m != nil {
			rest = rest[1:]
		}
	}
	if m == nil {
		return Quick{}, bad("attendu : code du set puis numéro, par exemple « ven 27 »")
	}
	q := Quick{Set: strings.ToUpper(m[1]), Number: m[2], Qty: 1}
	if d := digits.FindStringSubmatch(q.Number); d != nil {
		q.Number = fmt.Sprintf("%03s", d[1]) + d[2]
	} else if d := lettered.FindStringSubmatch(q.Number); d != nil {
		q.Number = d[1] + fmt.Sprintf("%02s", d[2]) + d[3] // tokens and runes are printed T02, R01a
	}
	seenQty := false
	for _, tok := range rest {
		switch {
		case tok == "f" || tok == "foil":
			if q.Finish != "" {
				return Quick{}, bad("finition indiquée deux fois")
			}
			q.Finish = "foil"
		case tok == "n" || tok == "normal" || tok == "nf":
			if q.Finish != "" {
				return Quick{}, bad("finition indiquée deux fois")
			}
			q.Finish = "normal"
		case variantWords[tok]:
			q.Variant += "-" + tok
		case tok == "en" || tok == "fr" || tok == "zh":
			q.Lang = strings.ToUpper(tok)
		case quickQty.MatchString(tok) && !seenQty:
			n, _ := strconv.Atoi(strings.TrimPrefix(tok, "x"))
			if n == 0 {
				return Quick{}, bad("quantité nulle")
			}
			q.Qty, seenQty = n, true
		default:
			return Quick{}, bad("« %s » non compris (f, n, en, fr, zh, x3, -1, promo, metal)", tok)
		}
	}
	return q, nil
}

// QuickAdd parses a quick-entry line and writes it.
func QuickAdd(ctx context.Context, db *sql.DB, text, defaultLang, origin, day string) (Movement, error) {
	q, err := ParseQuick(text)
	if err != nil {
		return Movement{}, err
	}
	if q.Lang == "" {
		q.Lang = defaultLang
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM card_set WHERE code = ?`, q.Set).Scan(&n); err != nil {
		return Movement{}, err
	}
	if n == 0 {
		return Movement{}, bad("set inconnu : %s", q.Set)
	}
	if origin == "" {
		origin = "saisie"
	}
	return Add(ctx, db, Input{Key: strings.ToLower(q.Set) + "-" + q.Number + q.Variant, Finish: q.Finish, Lang: q.Lang, Qty: q.Qty, Origin: origin}, day)
}

const selectMovement = `SELECT m.id, c.riftbound_id, s.code, c.collector_number, c.name, cf.finish, m.lang, m.qty, m.moved_on,
	m.created_at, COALESCE(m.origin,''), COALESCE(m.note,''), COALESCE(m.batch,''), m.reverses,
	EXISTS (SELECT 1 FROM movement r WHERE r.reverses = m.id), q.price_cents,
	(SELECT pu.paid_cents FROM purchase pu WHERE pu.kind = 'movement' AND pu.ref_id = m.id),
	COALESCE((SELECT pu.for_resale FROM purchase pu WHERE pu.kind = 'movement' AND pu.ref_id = m.id), 0),
	(SELECT sa.received_cents FROM sale sa WHERE sa.movement_id = m.id)
	FROM movement m
	JOIN card_finish cf ON cf.id = m.card_finish_id
	JOIN card c ON c.id = cf.card_id
	JOIN card_set s ON s.id = c.set_id
	LEFT JOIN card_quote q ON q.card_finish_id = cf.id `

func scan(row interface{ Scan(...any) error }) (Movement, error) {
	var m Movement
	var rev sql.NullInt64
	var price, paid, received sql.NullInt64
	err := row.Scan(&m.ID, &m.Key, &m.Set, &m.Number, &m.Name, &m.Finish, &m.Lang, &m.Qty, &m.Day, &m.CreatedAt,
		&m.Origin, &m.Note, &m.Batch, &rev, &m.Undone, &price, &paid, &m.ForResale, &received)
	if received.Valid {
		r := int(received.Int64)
		m.Received = &r
	}
	if paid.Valid {
		p := int(paid.Int64)
		m.PaidCents = &p
	}
	if rev.Valid {
		m.Reverses = &rev.Int64
	}
	if price.Valid {
		p := int(price.Int64)
		m.PriceCents = &p
	}
	return m, err
}

func get(ctx context.Context, db execer, id int64) (Movement, error) {
	return scan(db.QueryRowContext(ctx, selectMovement+`WHERE m.id = ?`, id))
}

// List returns the latest lines, newest first; key narrows it to one card.
func List(ctx context.Context, db *sql.DB, limit int, key string) ([]Movement, error) {
	if limit <= 0 || limit > 5000 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, selectMovement+`WHERE (? = '' OR c.riftbound_id = ?) ORDER BY m.id DESC LIMIT ?`, key, key, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Movement{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
