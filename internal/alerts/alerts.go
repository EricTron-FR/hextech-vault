// Package alerts tells the owner when a wished card falls to the price they set: a notice in the
// app, kept until read, and an e-mail when an account is configured.
package alerts

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Alert is one wished card whose price is at or under its threshold.
type Alert struct {
	Key, Set, Number, Name string
	Finish                 string // the cheapest finish, the one quoted
	PriceCents, MaxCents   int    // PriceCents: the lowest offer
}

// Due returns the wishes to tell about: the lowest offer (Cardmarket "low", the average sale when
// there is none) of the cheapest finish is at the threshold or under,
// and no alert was sent for that fall at this price or lower. A wish whose price is back above
// its threshold is rearmed, so that the next fall is told again.
func Due(ctx context.Context, db *sql.DB) ([]Alert, error) {
	const cheapest = `(SELECT MIN(q.low_cents) FROM card_quote q WHERE q.card_id = wish.card_id AND q.low_cents IS NOT NULL)`
	if _, err := db.ExecContext(ctx, `UPDATE wish SET alerted_cents = NULL
		WHERE alerted_cents IS NOT NULL AND (max_cents IS NULL OR `+cheapest+` > max_cents)`); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT c.riftbound_id, s.code, c.collector_number, c.name, q.finish, q.low_cents, w.max_cents
		FROM wish w
		JOIN card c ON c.id = w.card_id
		JOIN card_set s ON s.id = c.set_id
		JOIN card_quote q ON q.card_id = c.id AND q.low_cents IS NOT NULL
		WHERE w.max_cents IS NOT NULL AND q.low_cents <= w.max_cents
		  AND (w.alerted_cents IS NULL OR q.low_cents < w.alerted_cents)
		  AND q.low_cents = (SELECT MIN(o.low_cents) FROM card_quote o WHERE o.card_id = c.id AND o.low_cents IS NOT NULL)
		GROUP BY c.id
		ORDER BY c.riftbound_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.Key, &a.Set, &a.Number, &a.Name, &a.Finish, &a.PriceCents, &a.MaxCents); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Raise turns the wishes that are due into notices for the app and returns them.
func Raise(ctx context.Context, db *sql.DB, day string) ([]Alert, error) {
	due, err := Due(ctx, db)
	if err != nil {
		return nil, err
	}
	return due, Mark(ctx, db, due, day)
}

// Seen records that the owner has read the notices.
func Seen(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `UPDATE wish SET alert_seen = 1 WHERE alert_seen = 0`)
	return err
}

// Mark records the alerts as told and unread, so that the same price is not told twice.
func Mark(ctx context.Context, db *sql.DB, sent []Alert, day string) error {
	for _, a := range sent {
		if _, err := db.ExecContext(ctx, `UPDATE wish SET alerted_cents = ?, alerted_on = ?, alert_seen = 0
			WHERE card_id = (SELECT id FROM card WHERE riftbound_id = ?)`, a.PriceCents, day, a.Key); err != nil {
			return err
		}
	}
	return nil
}

func euros(cents int) string {
	return fmt.Sprintf("%d,%02d €", cents/100, cents%100)
}

// Summary says the same in two short lines, for a notification on a phone.
func Summary(list []Alert) (title, body string) {
	if len(list) == 1 {
		return list[0].Name + " sous ton prix", fmt.Sprintf("%s (seuil %s)", euros(list[0].PriceCents), euros(list[0].MaxCents))
	}
	const shown = 4
	var parts []string
	for i, a := range list {
		if i == shown {
			break
		}
		parts = append(parts, a.Name+" "+euros(a.PriceCents))
	}
	body = strings.Join(parts, ", ")
	if len(list) > shown {
		body += fmt.Sprintf(" et %d autres", len(list)-shown)
	}
	return fmt.Sprintf("%d cartes sous ton prix", len(list)), body
}

// Message writes the e-mail for a list of alerts. appURL, when given, links each card to its page.
func Message(list []Alert, appURL string) (subject, body string) {
	subject = fmt.Sprintf("Hextech Vault : %d cartes sous ton prix", len(list))
	if len(list) == 1 {
		subject = "Hextech Vault : " + list[0].Name + " sous ton prix"
	}
	var b strings.Builder
	b.WriteString("Au relevé de ce matin :\n\n")
	for _, a := range list {
		finish := "non-foil"
		if a.Finish == "foil" {
			finish = "foil"
		}
		fmt.Fprintf(&b, "%s-%s %s (%s) : %s (seuil %s)\n", a.Set, a.Number, a.Name, finish, euros(a.PriceCents), euros(a.MaxCents))
		if appURL != "" {
			fmt.Fprintf(&b, "  %s/wishlist?c=%s\n", strings.TrimRight(appURL, "/"), a.Key)
		}
		b.WriteString("\n")
	}
	b.WriteString("Prix : offre la plus basse sur Cardmarket ce matin. Une carte n'est signalée qu'une fois par baisse.\n")
	return subject, b.String()
}

// Mailer sends through an SMTP account. Port 465 speaks TLS from the first byte; any other port
// starts in clear and must upgrade (STARTTLS) before the password is sent.
type Mailer struct {
	Host, Port, User, Pass, From, To string
}

func (m Mailer) Configured() bool {
	return m.Host != "" && m.To != "" && m.User != "" && m.Pass != ""
}

func (m Mailer) Send(subject, body string) error {
	from := m.From
	if from == "" {
		from = m.User
	}
	port := m.Port
	if port == "" {
		port = "587"
	}
	msg := []byte("From: " + from + "\r\nTo: " + m.To + "\r\nSubject: " + mimeWord(subject) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(body, "\n", "\r\n"))
	addr := net.JoinHostPort(m.Host, port)
	auth := smtp.PlainAuth("", m.User, m.Pass, m.Host)
	if port != "465" {
		return smtp.SendMail(addr, auth, from, []string{m.To}, msg) // refuses to send the password without TLS
	}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 30 * time.Second}, "tcp", addr, &tls.Config{ServerName: m.Host})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Auth(auth); err != nil {
		return err
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// mimeWord encodes a header value that is not plain ASCII.
func mimeWord(s string) string {
	for _, r := range s {
		if r > 126 {
			return mimeEncode(s)
		}
	}
	return s
}

func mimeEncode(s string) string { return mime.QEncoding.Encode("utf-8", s) }

// ownedHigh is the dearest lowest offer among the finishes of a watched card that are in the collection.
const ownedHigh = `(SELECT MAX(q.low_cents) FROM card_quote q
	WHERE q.card_id = price_watch.card_id AND q.low_cents IS NOT NULL
	  AND EXISTS (SELECT 1 FROM holding h WHERE h.card_finish_id = q.card_finish_id))`

// DueHigh returns the owned cards to tell about: the lowest offer for an owned finish is the price asked
// or more, and no alert was raised for that rise at this price or higher. MaxCents carries the
// price asked. A card back under its price, or no longer owned, is rearmed.
func DueHigh(ctx context.Context, db *sql.DB) ([]Alert, error) {
	if _, err := db.ExecContext(ctx, `UPDATE price_watch SET alerted_cents = NULL
		WHERE alerted_cents IS NOT NULL AND COALESCE(`+ownedHigh+`, 0) < min_cents`); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT c.riftbound_id, s.code, c.collector_number, c.name, q.finish, q.low_cents, w.min_cents
		FROM price_watch w
		JOIN card c ON c.id = w.card_id
		JOIN card_set s ON s.id = c.set_id
		JOIN card_quote q ON q.card_id = c.id AND q.low_cents IS NOT NULL
		WHERE EXISTS (SELECT 1 FROM holding h WHERE h.card_finish_id = q.card_finish_id)
		  AND q.low_cents >= w.min_cents
		  AND (w.alerted_cents IS NULL OR q.low_cents > w.alerted_cents)
		  AND q.low_cents = (SELECT MAX(o.low_cents) FROM card_quote o WHERE o.card_id = c.id AND o.low_cents IS NOT NULL
		                       AND EXISTS (SELECT 1 FROM holding h WHERE h.card_finish_id = o.card_finish_id))
		GROUP BY c.id
		ORDER BY c.riftbound_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alert
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.Key, &a.Set, &a.Number, &a.Name, &a.Finish, &a.PriceCents, &a.MaxCents); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// RaiseHigh turns the owned cards that reached their price into notices for the app and returns them.
func RaiseHigh(ctx context.Context, db *sql.DB, day string) ([]Alert, error) {
	due, err := DueHigh(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, a := range due {
		if _, err := db.ExecContext(ctx, `UPDATE price_watch SET alerted_cents = ?, alerted_on = ?, alert_seen = 0
			WHERE card_id = (SELECT id FROM card WHERE riftbound_id = ?)`, a.PriceCents, day, a.Key); err != nil {
			return due, err
		}
	}
	return due, nil
}

// SeenHigh records that the owner has read the notices about owned cards.
func SeenHigh(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `UPDATE price_watch SET alert_seen = 1 WHERE alert_seen = 0`)
	return err
}

// SummaryHigh is Summary for owned cards that went up to the price asked.
func SummaryHigh(list []Alert) (title, body string) {
	if len(list) == 1 {
		return list[0].Name + " au-dessus de ton prix", fmt.Sprintf("%s (seuil %s)", euros(list[0].PriceCents), euros(list[0].MaxCents))
	}
	const shown = 4
	var parts []string
	for i, a := range list {
		if i == shown {
			break
		}
		parts = append(parts, a.Name+" "+euros(a.PriceCents))
	}
	body = strings.Join(parts, ", ")
	if len(list) > shown {
		body += fmt.Sprintf(" et %d autres", len(list)-shown)
	}
	return fmt.Sprintf("%d cartes au-dessus de ton prix", len(list)), body
}
