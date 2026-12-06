// Package rifthunt reads RiftHunt's bulk card file (https://rifthunt.com/api).
//
// It is the second opinion on which Cardmarket product a card is, the source of
// the image addresses (on Riot's own CDN), and it fills the few cards the main
// source lacks. The file is free to use without a key; its documentation asks
// to fetch bulk files at most once a day.
package rifthunt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"riftbound/internal/catalogue"
)

const (
	DefaultBaseURL = "https://api.rifthunt.com"
	userAgent      = "riftbound-collection/0.1 (collection personnelle, un relevé par jour)"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// Card is one line of the bulk file.
type Card struct {
	Key     string // set and number, lowercase, without the printed total: "ogn-303*"
	SetCode string
	Number  string // "303*", "r01"
	Total   *int   // N of "001/N" when the id carries it

	Name, Type, Supertype, Rarity string
	Variant                       string // base, alternate, overnumbered, signature, showcase, or ""
	Domains                       []string
	Energy, Might, Power          *int
	Finishes                      []string
	CardmarketID, TCGPlayerID     *int
	ImageURL                      string
}

type apiCard struct {
	RiftboundID  string   `json:"riftboundId"`
	Set          string   `json:"set"`
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	Supertype    *string  `json:"supertype"`
	Rarity       string   `json:"rarity"`
	Variant      *string  `json:"variant"`
	Domains      []string `json:"domains"`
	Energy       *int     `json:"energy"`
	Might        *int     `json:"might"`
	Power        *int     `json:"power"`
	Finishes     []string `json:"finishes"`
	CardmarketID *string  `json:"cardmarketId"`
	TCGID        *string  `json:"tcgId"`
	ImgURL       string   `json:"imgUrl"`
}

var (
	withTotal  = regexp.MustCompile(`^([a-z0-9]+)-(.+)-(\d+)$`)
	leadingInt = regexp.MustCompile(`^\d+`)
)

// Cards downloads the bulk card file.
func (c *Client) Cards(ctx context.Context) ([]Card, error) {
	httpc := c.HTTP
	if httpc == nil {
		httpc = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/bulk/cards", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rifthunt: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rifthunt: /bulk/cards: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("rifthunt: %w", err)
	}
	var body struct {
		Cards []apiCard `json:"cards"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("rifthunt: %w", err)
	}
	if len(body.Cards) == 0 {
		return nil, fmt.Errorf("rifthunt: fichier sans clé cards ou vide (format modifié ?)")
	}
	out := make([]Card, 0, len(body.Cards))
	for _, a := range body.Cards {
		if a.RiftboundID == "" || a.Set == "" || a.Name == "" {
			return nil, fmt.Errorf("rifthunt: carte sans identifiant, set ou nom (format modifié ?)")
		}
		card := Card{
			SetCode: a.Set, Name: a.Name, Type: a.Type, Rarity: a.Rarity, Domains: a.Domains,
			Energy: a.Energy, Might: a.Might, Power: a.Power, Finishes: a.Finishes, ImageURL: a.ImgURL,
			CardmarketID: atoi(a.CardmarketID), TCGPlayerID: atoi(a.TCGID),
		}
		if a.Supertype != nil {
			card.Supertype = *a.Supertype
		}
		if a.Variant != nil {
			card.Variant = *a.Variant
		}
		id := strings.ToLower(a.RiftboundID)
		if m := withTotal.FindStringSubmatch(id); m != nil {
			total, _ := strconv.Atoi(m[3])
			card.Key, card.Number, card.Total = m[1]+"-"+m[2], m[2], &total
		} else if _, rest, ok := strings.Cut(id, "-"); ok {
			card.Key, card.Number = id, rest
		} else {
			continue // no number: nothing to key it by
		}
		out = append(out, card)
	}
	return out, nil
}

func atoi(s *string) *int {
	if s == nil {
		return nil
	}
	n, err := strconv.Atoi(*s)
	if err != nil || n <= 0 {
		return nil
	}
	return &n
}

// MergeStats sums up one Merge.
type MergeStats struct {
	Agree        int      // both sources name the same Cardmarket product
	Filled       int      // only RiftHunt named one
	Diverged     int      // they name different products: the card is left unattached
	DivergedKeys []string // which cards
	Added        int      // cards only RiftHunt lists, in a set the main source has
	Images       int      // cards given an image address
}

// Merge completes the main catalogue with RiftHunt's file.
//
// A plain printing (no promo marker, not metal) is cross-checked: when the two
// sources name different Cardmarket products the card keeps none, because a
// wrong link prices the card wrongly without any sign of it. Promo and metal
// printings have no RiftHunt entry of their own; they only borrow the image of
// their number.
func Merge(base []catalogue.Card, extra []Card) ([]catalogue.Card, MergeStats) {
	var st MergeStats
	count := map[string]int{}
	for _, c := range extra {
		count[c.Key]++
	}
	byKey := map[string]Card{}
	for _, c := range extra {
		if count[c.Key] == 1 { // an id listed twice cannot be told apart
			byKey[c.Key] = c
		}
	}

	// One card numbered "005" by the main source and "005*" by this one, neither knowing the other
	// number: the same card. It takes this source's number, where its product and picture are.
	inBase := map[string]bool{}
	for _, c := range base {
		inBase[c.Key] = true
	}
	base = append([]catalogue.Card{}, base...)
	for i, c := range base {
		star, ok := byKey[c.Key+"*"]
		_, plainToo := byKey[c.Key]
		if !ok || plainToo || inBase[c.Key+"*"] || c.Key != strings.ToLower(c.SetCode+"-"+c.Number) || !sameName(c.Name, star.Name) {
			continue
		}
		base[i].Key, base[i].Number = star.Key, star.Number
	}

	out := make([]catalogue.Card, 0, len(base))
	have := map[string]bool{}
	sets := map[string]bool{}
	for _, c := range base {
		sets[c.SetCode] = true
		have[c.Key] = true
		plainKey := strings.ToLower(c.SetCode + "-" + c.Number)
		have[plainKey] = true
		other, ok := byKey[plainKey]
		if ok {
			if c.ImageURL == "" && other.ImageURL != "" {
				c.ImageURL = other.ImageURL
				st.Images++
			}
			if c.Key == plainKey {
				switch {
				case c.CardmarketID != nil && other.CardmarketID != nil && *c.CardmarketID == *other.CardmarketID:
					st.Agree++
				case c.CardmarketID != nil && other.CardmarketID != nil:
					st.Diverged++
					st.DivergedKeys = append(st.DivergedKeys, c.Key)
					c.CardmarketID = nil
				case c.CardmarketID == nil && other.CardmarketID != nil:
					id := *other.CardmarketID
					c.CardmarketID = &id
					st.Filled++
				}
				if c.TCGPlayerID == nil {
					c.TCGPlayerID = other.TCGPlayerID
				}
			}
		}
		out = append(out, c)
	}

	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := byKey[k]
		if have[k] || !sets[c.SetCode] {
			continue
		}
		out = append(out, toCatalogue(c))
		st.Added++
		if c.ImageURL != "" {
			st.Images++
		}
	}
	sort.Strings(st.DivergedKeys)
	return out, st
}

func toCatalogue(c Card) catalogue.Card {
	out := catalogue.Card{
		Key: c.Key, SetCode: c.SetCode, Number: c.Number, SetTotal: c.Total,
		Name: c.Name, Type: c.Type, Supertype: c.Supertype, Rarity: c.Rarity, Variant: "Standard",
		Domains: c.Domains, Energy: c.Energy, Might: c.Might, Power: c.Power,
		Finishes: c.Finishes, CardmarketID: c.CardmarketID, TCGPlayerID: c.TCGPlayerID,
		ImageURL: c.ImageURL, Source: "rifthunt",
	}
	switch c.Variant {
	case "alternate":
		out.Variant, out.AlternateArt = "Alt Art", true
	case "overnumbered":
		out.Variant, out.Overnumbered = "Overnumbered", true
	case "signature":
		out.Variant, out.Overnumbered, out.Signature = "Overnumbered", true, true
	case "showcase":
		out.Variant = "Showcase"
	}
	if len(out.Finishes) == 0 {
		out.Finishes = []string{"normal"}
	}
	if d := leadingInt.FindString(c.Number); d != "" {
		n, _ := strconv.Atoi(d)
		out.NumberInt = &n
	}
	return out
}

// sameName compares two names of one card: the main source writes a legend with its champion
// ("Ahri, Nine-Tailed Fox"), this one without, and they do not agree on apostrophes.
func sameName(a, b string) bool {
	fold := func(s string) string { return strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(s)) }
	a, b = fold(a), fold(b)
	return a == b || strings.HasSuffix(a, ", "+b) || strings.HasSuffix(b, ", "+a)
}
