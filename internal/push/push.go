// Package push sends notifications to the phones and browsers that subscribed (Web Push).
// A message goes, encrypted for the device, through the push service of its browser maker.
package push

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Subscription is what a browser hands over when its owner accepts notifications.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Notice is one notification. URL is the page opened when it is touched.
type Notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// keys returns the key pair that identifies this server to the push services, made at first use.
// Changing it would silently cut off every subscribed device, so it lives in the database.
func keys(ctx context.Context, db *sql.DB) (pub, priv string, err error) {
	read := func() error {
		rows, err := db.QueryContext(ctx, `SELECT key, value FROM setting WHERE key IN ('vapid_public', 'vapid_private')`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				return err
			}
			if k == "vapid_public" {
				pub = v
			} else {
				priv = v
			}
		}
		return rows.Err()
	}
	if err := read(); err != nil || (pub != "" && priv != "") {
		return pub, priv, err
	}
	priv, pub, err = webpush.GenerateVAPIDKeys()
	if err != nil {
		return "", "", err
	}
	// INSERT OR IGNORE: if another process made the keys meanwhile, theirs are kept and read back.
	if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO setting (key, value) VALUES ('vapid_public', ?), ('vapid_private', ?)`, pub, priv); err != nil {
		return "", "", err
	}
	pub, priv = "", ""
	return pub, priv, firstErr(read(), nil)
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// PublicKey is the key a browser needs to subscribe.
func PublicKey(ctx context.Context, db *sql.DB) (string, error) {
	pub, _, err := keys(ctx, db)
	return pub, err
}

// Subscribe records a device, or refreshes its keys if it is already known.
func Subscribe(ctx context.Context, db *sql.DB, s Subscription, day string) error {
	if !strings.HasPrefix(s.Endpoint, "https://") || s.Keys.P256dh == "" || s.Keys.Auth == "" {
		return errors.New("abonnement incomplet")
	}
	_, err := db.ExecContext(ctx, `INSERT INTO push_subscription (endpoint, p256dh, auth, created_on) VALUES (?, ?, ?, ?)
		ON CONFLICT(endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth`, s.Endpoint, s.Keys.P256dh, s.Keys.Auth, day)
	return err
}

func Unsubscribe(ctx context.Context, db *sql.DB, endpoint string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM push_subscription WHERE endpoint = ?`, endpoint)
	return err
}

func Count(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscription`).Scan(&n)
	return n, err
}

// Sender posts notices to the push services.
type Sender struct {
	Client *http.Client // nil = a client with a 20 s timeout
	// Contact identifies the sender to the push services, as they require: an https address or a
	// "mailto:". Empty = the address of a site that does not exist, which says nothing about the owner.
	Contact string
}

// Send tells every subscribed device and returns how many accepted. A device whose subscription
// has expired (404 or 410) is forgotten. An error is returned only when no device could be reached.
func (s Sender) Send(ctx context.Context, db *sql.DB, n Notice) (int, error) {
	rows, err := db.QueryContext(ctx, `SELECT endpoint, p256dh, auth FROM push_subscription`)
	if err != nil {
		return 0, err
	}
	var subs []webpush.Subscription
	for rows.Next() {
		var sub webpush.Subscription
		if err := rows.Scan(&sub.Endpoint, &sub.Keys.P256dh, &sub.Keys.Auth); err != nil {
			rows.Close()
			return 0, err
		}
		subs = append(subs, sub)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(subs) == 0 {
		return 0, err
	}
	pub, priv, err := keys(ctx, db)
	if err != nil {
		return 0, err
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	contact := s.Contact
	if contact == "" {
		contact = "https://riftbound.invalid"
	}
	msg, _ := json.Marshal(n)
	sent := 0
	var last error
	for i := range subs {
		resp, err := webpush.SendNotificationWithContext(ctx, msg, &subs[i], &webpush.Options{
			HTTPClient: client, Subscriber: contact, TTL: 12 * 3600, Urgency: webpush.UrgencyNormal,
			VAPIDPublicKey: pub, VAPIDPrivateKey: priv,
		})
		if err != nil {
			last = err
			continue
		}
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		resp.Body.Close()
		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			sent++
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			if err := Unsubscribe(ctx, db, subs[i].Endpoint); err != nil {
				last = err
			}
		default:
			last = fmt.Errorf("le service de notification a répondu %d : %s", resp.StatusCode, strings.TrimSpace(string(detail)))
		}
	}
	if sent == 0 && last != nil {
		return 0, last
	}
	return sent, nil
}
