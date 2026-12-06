// Package openrift reads the card catalogue and the Cardmarket product of each
// printing from the OpenRift public API (https://openrift.app/developers).
//
// The API needs no key. Its documentation asks for light traffic and a
// descriptive User-Agent, and asks not to mirror its images in bulk: this
// package makes two requests per run for the catalogue, one for the list of sealed
// products, one more per product whose cards are still unknown here, and never
// touches the images.
package openrift

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"riftbound/internal/catalogue"
)

const (
	DefaultBaseURL = "https://openrift.app"
	userAgent      = "riftbound-collection/0.1 (collection personnelle, un relevé par jour)"

	// minLinkedShare is the lowest share of cards carrying a Cardmarket product
	// for the answer to be trusted (86 % on 2026-12-05). Below it a field was most
	// likely renamed, and importing would drop every price link.
	minLinkedShare = 0.5
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

type apiCatalog struct {
	Sets []struct {
		ID       string `json:"id"`
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Releases map[string]struct {
			ReleasedAt *string `json:"releasedAt"`
		} `json:"releases"`
	} `json:"sets"`
	Cards map[string]struct {
		Name       string   `json:"name"`
		Types      []string `json:"types"`
		SuperTypes []string `json:"superTypes"`
		Domains    []string `json:"domains"`
		Tags       []string `json:"tags"`
		Might      *int     `json:"might"`
		Energy     *int     `json:"energy"`
		Power      *int     `json:"power"`
		Bans       *[]struct {
			Format string `json:"formatId"`
			Since  string `json:"bannedAt"`
			Reason string `json:"reason"`
		} `json:"bans"`
	} `json:"cards"`
	Printings map[string]apiPrinting `json:"printings"`
}

type apiPrinting struct {
	ShortCode      string   `json:"shortCode"`
	PublicCode     string   `json:"publicCode"`
	SetID          string   `json:"setId"`
	CardID         string   `json:"cardId"`
	Rarity         string   `json:"rarity"`
	ArtVariant     string   `json:"artVariant"`
	IsSigned       bool     `json:"isSigned"`
	IsOvernumbered bool     `json:"isOvernumbered"`
	Markers        []string `json:"markers"`
	Finish         string   `json:"finish"`
	Language       string   `json:"language"`
	PrintedName    string   `json:"printedName"`
	RulesText      *string  `json:"printedRulesText"`
	EffectText     *string  `json:"printedEffectText"`
	Images         []struct {
		ImageID string `json:"imageId"`
	} `json:"images"`
}

// chinese is OpenRift's code for simplified Chinese printings.
const chinese = "SC"

// traditional is its code for traditional Chinese printings (Taiwan). They only bring their text:
// the cards themselves are known from the English and simplified Chinese printings.
const traditional = "TC"

type apiLinks struct {
	Links map[string]map[string]struct {
		ProductID *int `json:"productId"`
	} `json:"links"`
}

// imageBase is where OpenRift serves card pictures: <id>-full.webp, <id>-240w.webp.
const imageBase = "https://openrift.app/media/cards/"

var (
	leadingInt   = regexp.MustCompile(`^\d+`)
	printedOutOf = regexp.MustCompile(`/(\d+)`)
)

// Catalogue returns one card per printing. OpenRift lists each finish as its own
// printing; the normal and foil printings of one card are merged back, since
// they share one Cardmarket product. Promo and metal printings stay separate
// cards: they are separate products.
// Extras is what the catalogue says besides the cards themselves.
type Extras struct {
	Texts []catalogue.Text
	Bans  []catalogue.Ban
	// BansKnown is false when the answer carries no ban field at all (format changed): the list kept must stay.
	BansKnown bool
}

func (c *Client) Catalogue(ctx context.Context) ([]catalogue.Card, []catalogue.Set, Extras, error) {
	var cat apiCatalog
	if err := c.get(ctx, "/api/v1/catalog?langs=EN,"+chinese+","+traditional, &cat); err != nil {
		return nil, nil, Extras{}, err
	}
	if len(cat.Printings) == 0 || len(cat.Cards) == 0 || len(cat.Sets) == 0 {
		return nil, nil, Extras{}, fmt.Errorf("openrift: catalogue sans sets, cartes ou impressions (format modifié ?)")
	}
	var links apiLinks
	if err := c.get(ctx, "/api/v1/prices/links", &links); err != nil {
		return nil, nil, Extras{}, err
	}
	if len(links.Links) == 0 {
		return nil, nil, Extras{}, fmt.Errorf("openrift: aucun lien de prix (format modifié ?)")
	}

	setCode := map[string]string{}
	var sets []catalogue.Set
	for _, s := range cat.Sets {
		if s.ID == "" || s.Slug == "" {
			return nil, nil, Extras{}, fmt.Errorf("openrift: set sans identifiant ou sans code")
		}
		setCode[s.ID] = s.Slug
		sets = append(sets, catalogue.Set{Code: s.Slug, Name: s.Name, ReleasedOn: released(s.Releases)})
	}

	type group struct {
		chinese  bool // made of Chinese printings only
		card     catalogue.Card
		finishes map[string]bool
		products map[int]bool
	}
	groups := map[string]*group{}
	// Sorted ids keep the result identical from one run to the next.
	ids := make([]string, 0, len(cat.Printings))
	for id := range cat.Printings {
		ids = append(ids, id)
	}
	// English printings first, in a stable order: a Chinese printing only counts when no English
	// printing has its key (a Chinese-only promo, an overnumbered card released in China alone).
	sort.Slice(ids, func(a, b int) bool {
		ca, cb := cat.Printings[ids[a]].Language == chinese, cat.Printings[ids[b]].Language == chinese
		if ca != cb {
			return cb
		}
		return ids[a] < ids[b]
	})
	for _, id := range ids {
		p := cat.Printings[id]
		if p.Language == traditional {
			continue
		}
		foreign := p.Language == chinese
		set, ok := setCode[p.SetID]
		info, okCard := cat.Cards[p.CardID]
		if !ok || !okCard || p.ShortCode == "" || p.Rarity == "" || p.Finish == "" || info.Name == "" {
			return nil, nil, Extras{}, fmt.Errorf("openrift: impression %s incomplète (format modifié ?)", id)
		}
		key, number, markers, metal, numbered := cardKey(set, p)
		if !numbered {
			continue // tokens published under the bare set code: nothing to key them by
		}
		g := groups[key]
		if g != nil && foreign && !g.chinese {
			continue // the Chinese printing of a card known in English: same card, held in ZH
		}
		if g == nil {
			g = &group{chinese: foreign, finishes: map[string]bool{}, products: map[int]bool{}}
			name := cardName(info.Name, info.Types, info.Tags)
			g.card = catalogue.Card{
				Key: key, SetCode: set, Number: number,
				Name: name, Type: title(first(info.Types)), Supertype: title(first(info.SuperTypes)),
				Rarity: title(p.Rarity), Variant: variant(p, markers, metal),
				Energy: info.Energy, Might: info.Might, Power: info.Power,
				AlternateArt: p.ArtVariant == "altart", Overnumbered: p.IsOvernumbered, Signature: p.IsSigned,
				Source: "openrift",
			}
			for _, d := range info.Domains {
				g.card.Domains = append(g.card.Domains, title(d))
			}
			if d := leadingInt.FindString(number); d != "" {
				n, _ := strconv.Atoi(d)
				g.card.NumberInt = &n
			}
			if m := printedOutOf.FindStringSubmatch(p.PublicCode); m != nil {
				n, _ := strconv.Atoi(m[1])
				g.card.SetTotal = &n
			}
			if foreign {
				// Outside the set's own numbering: never a base card, whatever its number.
				g.card.SetTotal = nil
				if g.card.Variant == "Standard" {
					g.card.Variant = "Chinese"
				} else {
					g.card.Variant += " (Chinese)"
				}
				if len(p.Images) > 0 && p.Images[0].ImageID != "" {
					g.card.ImageURL = imageBase + p.Images[0].ImageID + "-full.webp"
				}
			}
			// English cards get their picture from the second source; OpenRift's is kept for the few it lacks
			// (a bundle's promo), so that its pictures are not copied in bulk.
			if !foreign && len(p.Images) > 0 && p.Images[0].ImageID != "" {
				g.card.SpareImageURL = imageBase + p.Images[0].ImageID + "-full.webp"
			}
			groups[key] = g
		}
		g.finishes[finishOf(p)] = true
		if l := links.Links[id]; l != nil {
			if cmk := l["cardmarket"]; cmk.ProductID != nil && *cmk.ProductID > 0 {
				g.products[*cmk.ProductID] = true
			}
			if tcg := l["tcgplayer"]; tcg.ProductID != nil && g.card.TCGPlayerID == nil {
				g.card.TCGPlayerID = tcg.ProductID
			}
		}
	}

	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var cards []catalogue.Card
	linked := 0
	for _, k := range keys {
		g := groups[k]
		for _, f := range []string{"normal", "foil"} {
			if g.finishes[f] {
				g.card.Finishes = append(g.card.Finishes, f)
			}
		}
		// Several products for one card means the printings cannot be told apart: no link.
		if len(g.products) == 1 {
			for id := range g.products {
				id := id
				g.card.CardmarketID = &id
			}
			linked++
		}
		cards = append(cards, g.card)
	}
	if float64(linked) < minLinkedShare*float64(len(cards)) {
		return nil, nil, Extras{}, fmt.Errorf("openrift: %d cartes sur %d seulement ont un produit Cardmarket (format modifié ?)", linked, len(cards))
	}
	extras := Extras{Texts: texts(cat, ids)}
	// Banned in constructed play ("standard"), the format of the tournaments.
	for _, info := range cat.Cards {
		if info.Bans == nil {
			continue
		}
		extras.BansKnown = true
		for _, b := range *info.Bans {
			if b.Format == "standard" {
				extras.Bans = append(extras.Bans, catalogue.Ban{Card: cardName(info.Name, info.Types, info.Tags), Since: b.Since, Reason: b.Reason})
			}
		}
	}
	sort.Slice(extras.Bans, func(a, b int) bool { return extras.Bans[a].Card < extras.Bans[b].Card })
	return cards, sets, extras, nil
}

// texts keeps, for each card and language, what one of its printings says: the first one in the
// order of ids that carries a rules text, or failing that just its printed name.
func texts(cat apiCatalog, ids []string) []catalogue.Text {
	type key struct{ card, lang string }
	found := map[key]catalogue.Text{}
	var order []key
	for _, id := range ids {
		p := cat.Printings[id]
		info, ok := cat.Cards[p.CardID]
		if !ok || p.PrintedName == "" || (p.Language != "EN" && p.Language != chinese && p.Language != traditional) {
			continue
		}
		t := catalogue.Text{Card: cardName(info.Name, info.Types, info.Tags), Lang: p.Language, Name: p.PrintedName}
		if p.RulesText != nil {
			t.Rules = *p.RulesText
		}
		if p.EffectText != nil {
			t.Effect = *p.EffectText
		}
		k := key{t.Card, t.Lang}
		old, seen := found[k]
		if !seen {
			order = append(order, k)
		}
		if !seen || (old.Rules == "" && t.Rules != "") {
			found[k] = t
		}
	}
	out := make([]catalogue.Text, 0, len(order))
	for _, k := range order {
		out = append(out, found[k])
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Card != out[b].Card {
			return out[a].Card < out[b].Card
		}
		return out[a].Lang < out[b].Lang
	})
	return out
}

// cardName is the name a card goes by. A legend is printed under its title alone ("Nine-Tailed
// Fox"); every marketplace lists it with its champion ("Ahri, Nine-Tailed Fox").
func cardName(name string, types, tags []string) string {
	if first(types) == "legend" && len(tags) > 0 && !strings.HasPrefix(name, tags[0]) {
		return tags[0] + ", " + name
	}
	return name
}

func variant(p apiPrinting, markers []string, metal bool) string {
	switch {
	case metal && p.Finish == "metal-deluxe":
		return "Metal Deluxe"
	case metal:
		return "Metal"
	case len(markers) > 0:
		return "Promo"
	case p.IsOvernumbered:
		return "Overnumbered"
	case p.ArtVariant != "" && p.ArtVariant != "normal":
		return "Alt Art"
	}
	return "Standard"
}

// released prefers the English release date, then the earliest known one.
func released(r map[string]struct {
	ReleasedAt *string `json:"releasedAt"`
}) string {
	if en, ok := r["EN"]; ok && en.ReleasedAt != nil {
		return *en.ReleasedAt
	}
	best := ""
	for _, v := range r {
		if v.ReleasedAt != nil && (best == "" || *v.ReleasedAt < best) {
			best = *v.ReleasedAt
		}
	}
	return best
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// title turns the API's lowercase slugs ("common", "unit") into the labels the
// rest of the application uses ("Common", "Unit").
func title(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	httpc := c.HTTP
	if httpc == nil {
		httpc = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpc.Do(req)
	if err != nil {
		return fmt.Errorf("openrift: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("openrift: %s: HTTP %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("openrift: %s: %w", path, err)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("openrift: %s: %w", path, err)
	}
	return nil
}

// cardKey is the key of the card a printing belongs to: its code, its markers, and its finish
// when it is a metal card. A printing published under the bare set code has none.
func cardKey(set string, p apiPrinting) (key, number string, markers []string, metal, ok bool) {
	number, numbered := strings.CutPrefix(p.ShortCode, set+"-")
	if !numbered || number == "" {
		return "", "", nil, false, false
	}
	markers = append([]string{}, p.Markers...)
	sort.Strings(markers)
	key = strings.ToLower(p.ShortCode)
	for _, m := range markers {
		key += "-" + m
	}
	metal = strings.HasPrefix(p.Finish, "metal")
	if metal {
		key += "-" + p.Finish
	}
	return key, number, markers, metal, true
}

// finishOf folds OpenRift's finishes into the two the schema knows; a metal card is its own card, in foil.
func finishOf(p apiPrinting) string {
	if strings.HasPrefix(p.Finish, "metal") || strings.HasSuffix(p.Finish, "foil") {
		return "foil"
	}
	return "normal"
}

// Box is a sealed product whose cards are fixed and known, under the name Cardmarket sells it.
type Box struct {
	Name  string
	Lines []BoxLine
}

type BoxLine struct {
	Key    string
	Finish string
	Qty    int
}

var (
	championDeck = regexp.MustCompile(`^\S+ Champion Deck - (.+)$`)
	showdownDeck = regexp.MustCompile(`^\S+ Showdown Deck - (.+)$`)
)

// marketName turns OpenRift's name of a product into Cardmarket's, or "" when Cardmarket has no
// product for it alone (a pre-rift kit is sold there without saying whose it is).
func marketName(name string) string {
	if m := championDeck.FindStringSubmatch(name); m != nil {
		return m[1] + " Champion Deck"
	}
	if m := showdownDeck.FindStringSubmatch(name); m != nil {
		return m[1] + " Showdown Decks"
	}
	if strings.HasSuffix(name, ": Proving Grounds") {
		return "Proving Grounds"
	}
	return ""
}

// Boxes returns the cards of the sealed products that want says are worth reading: one request
// for the list, one per product read.
func (c *Client) Boxes(ctx context.Context, want func(name string) bool) ([]Box, error) {
	var list struct {
		Products []struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"products"`
	}
	if err := c.get(ctx, "/api/v1/products", &list); err != nil {
		return nil, err
	}
	if len(list.Products) == 0 {
		return nil, fmt.Errorf("openrift: aucun produit scellé (format modifié ?)")
	}
	var out []Box
	for _, p := range list.Products {
		name := marketName(p.Name)
		if name == "" || p.Slug == "" || !want(name) {
			continue
		}
		var detail struct {
			Contents []struct {
				PrintingID string `json:"printingId"`
				Quantity   int    `json:"quantity"`
			} `json:"contents"`
			Printings []struct {
				PrintingID string `json:"printingId"`
				apiPrinting
			} `json:"printings"`
			Sets []struct {
				ID   string `json:"id"`
				Slug string `json:"slug"`
			} `json:"sets"`
		}
		if err := c.get(ctx, "/api/v1/products/"+url.PathEscape(p.Slug), &detail); err != nil {
			return out, err
		}
		setCode := map[string]string{}
		for _, s := range detail.Sets {
			setCode[s.ID] = s.Slug
		}
		printing := map[string]apiPrinting{}
		for _, pr := range detail.Printings {
			printing[pr.PrintingID] = pr.apiPrinting
		}
		box := Box{Name: name}
		qty := map[BoxLine]int{}
		for _, line := range detail.Contents {
			pr, ok := printing[line.PrintingID]
			if !ok || line.Quantity <= 0 {
				return out, fmt.Errorf("openrift: produit %s : ligne sans impression ou sans quantité (format modifié ?)", p.Slug)
			}
			key, _, _, _, numbered := cardKey(setCode[pr.SetID], pr)
			if !numbered {
				continue // a token: no card to hold it
			}
			l := BoxLine{Key: key, Finish: finishOf(pr)}
			if qty[l] == 0 {
				box.Lines = append(box.Lines, l)
			}
			qty[l] += line.Quantity
		}
		for i := range box.Lines {
			box.Lines[i].Qty = qty[box.Lines[i]]
		}
		if len(box.Lines) > 0 {
			out = append(out, box)
		}
	}
	return out, nil
}
