package openrift

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"riftbound/internal/catalogue"
)

func client(t *testing.T, override map[string]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" || strings.HasPrefix(r.Header.Get("User-Agent"), "Go-http-client") {
			t.Errorf("request without a descriptive User-Agent: %q", r.Header.Get("User-Agent"))
		}
		if body, ok := override[r.URL.Path]; ok {
			if body == "500" {
				http.Error(w, "boom", 500)
				return
			}
			w.Write([]byte(body))
			return
		}
		switch {
		case r.URL.Path == "/api/v1/catalog" && r.URL.Query().Get("langs") == "EN,SC,TC":
			b, _ := os.ReadFile("testdata/catalog.json")
			w.Write(b)
		case r.URL.Path == "/api/v1/prices/links":
			b, _ := os.ReadFile("testdata/links.json")
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL}
}

func fetch(t *testing.T) (map[string]catalogue.Card, []catalogue.Set) {
	t.Helper()
	cards, sets, _, err := client(t, nil).Catalogue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]catalogue.Card{}
	for _, c := range cards {
		if _, dup := m[c.Key]; dup {
			t.Fatalf("key %s returned twice", c.Key)
		}
		m[c.Key] = c
	}
	return m, sets
}

func cm(c catalogue.Card) int {
	if c.CardmarketID == nil {
		return 0
	}
	return *c.CardmarketID
}

func TestCatalogueGroupsFinishesOfOnePrinting(t *testing.T) {
	m, _ := fetch(t)
	c := m["ogn-001"]
	if !reflect.DeepEqual(c.Finishes, []string{"normal", "foil"}) || cm(c) != 845712 {
		t.Errorf("ogn-001 finishes=%v cardmarket=%d", c.Finishes, cm(c))
	}
	if c.Name != "Blazing Scorcher" || c.SetCode != "OGN" || c.Number != "001" || c.NumberInt == nil || *c.NumberInt != 1 ||
		c.Rarity != "Common" || c.Type != "Unit" || c.Variant != "Standard" || c.Source != "openrift" ||
		c.SetTotal == nil || *c.SetTotal != 298 || !reflect.DeepEqual(c.Domains, []string{"Fury"}) ||
		c.Energy == nil || *c.Energy != 5 || c.TCGPlayerID == nil || *c.TCGPlayerID != 652771 {
		t.Errorf("ogn-001 = %+v", c)
	}
	if r := m["rad-001"]; r.SetTotal == nil || *r.SetTotal != 167 || r.SetCode != "RAD" {
		t.Errorf("rad-001 = %+v (public code RAD-001/167-EN)", r)
	}
}

func TestCatalogueSeparatesPromoAndMetalPrintings(t *testing.T) {
	m, _ := fetch(t)
	promo := m["ogn-255-promo"]
	if cm(promo) != 855678 || promo.Variant != "Promo" || !reflect.DeepEqual(promo.Finishes, []string{"foil"}) || promo.Number != "255" {
		t.Errorf("ogn-255-promo = %+v", promo)
	}
	if base := m["ogn-255"]; cm(base) != 847455 || base.Variant != "Standard" || base.Rarity != "Rare" || base.Type != "Legend" || base.Name != "Ahri, Nine-Tailed Fox" {
		t.Errorf("ogn-255 = %+v", base)
	}
	for _, key := range []string{"ogn-255-promo-metal", "ogn-255-promo-metal-deluxe"} {
		c, ok := m[key]
		if !ok || cm(c) != 0 || !reflect.DeepEqual(c.Finishes, []string{"foil"}) || !strings.HasPrefix(c.Variant, "Metal") {
			t.Errorf("%s = %+v (found %v)", key, c, ok)
		}
	}
	if p := m["ogs-001-promo"]; cm(p) != 874121 || cm(m["ogs-001"]) != 847523 {
		t.Errorf("ogs-001 promo/base cardmarket = %d / %d", cm(p), cm(m["ogs-001"]))
	}
}

func TestCatalogueVariants(t *testing.T) {
	m, _ := fetch(t)
	if c := m["ogn-303*"]; !c.Signature || !c.Overnumbered || c.Variant != "Overnumbered" || cm(c) != 847508 || c.Number != "303*" || *c.NumberInt != 303 {
		t.Errorf("ogn-303* = %+v", c)
	}
	if c := m["ogn-303"]; c.Signature || !c.Overnumbered || cm(c) != 847507 {
		t.Errorf("ogn-303 = %+v", c)
	}
	if c := m["ogn-007a"]; !c.AlternateArt || c.Variant != "Alt Art" || c.Number != "007a" || c.Rarity != "Showcase" {
		t.Errorf("ogn-007a = %+v", c)
	}
}

func TestCatalogueAmbiguousGroups(t *testing.T) {
	m, _ := fetch(t)
	// Two normal printings of UNL-T02 point at two different products: no way to tell which is which.
	if c, ok := m["unl-t02"]; !ok || cm(c) != 0 || !reflect.DeepEqual(c.Finishes, []string{"normal"}) || c.NumberInt != nil {
		t.Errorf("unl-t02 = %+v (found %v), want it listed without a Cardmarket id", c, ok)
	}
	// One printing of OGN-279 has no link, the others agree: the card keeps the id.
	if c := m["ogn-279"]; cm(c) != 847479 || !reflect.DeepEqual(c.Finishes, []string{"normal", "foil"}) {
		t.Errorf("ogn-279 = %+v", c)
	}
	// Tokens published under the bare set code have no number to key them by.
	for key := range m {
		if !strings.Contains(key, "-") {
			t.Errorf("card %q has no number and must be skipped", key)
		}
	}
}

func TestCatalogueSets(t *testing.T) {
	_, sets := fetch(t)
	by := map[string]catalogue.Set{}
	for _, s := range sets {
		by[s.Code] = s
	}
	if s := by["OGN"]; s.Name != "Origins" || s.ReleasedOn != "2025-10-31" {
		t.Errorf("OGN = %+v", s)
	}
	if _, ok := by["RAD"]; !ok {
		t.Error("RAD missing")
	}
}

func TestCatalogueErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"catalog HTTP 500":          {"/api/v1/catalog": "500"},
		"links HTTP 500":            {"/api/v1/prices/links": "500"},
		"catalog of another shape":  {"/api/v1/catalog": `{"items":[]}`},
		"links of another shape":    {"/api/v1/prices/links": `{"data":{}}`},
		"links without any product": {"/api/v1/prices/links": `{"links":{"x":{"cardmarket":{"available":false}}}}`},
	}
	for name, override := range cases {
		if _, _, _, err := client(t, override).Catalogue(context.Background()); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	renamed, _ := os.ReadFile("testdata/catalog.json")
	body := strings.ReplaceAll(string(renamed), `"rarity"`, `"rarityTier"`)
	if _, _, _, err := client(t, map[string]string{"/api/v1/catalog": body}).Catalogue(context.Background()); err == nil {
		t.Error("rarity field renamed: want an error, the import would blank it on every card")
	}
}

// Printings that exist in Chinese only become cards of their own; the Chinese printing of an
// English card adds nothing.
func TestCatalogueAddsChineseOnlyPrintings(t *testing.T) {
	cards, _ := fetch(t)
	over, ok := cards["rad-184"]
	if !ok || over.Variant != "Overnumbered (Chinese)" || !over.Overnumbered || !reflect.DeepEqual(over.Finishes, []string{"foil"}) ||
		over.ImageURL != "https://openrift.app/media/cards/img-over-full.webp" || over.SetTotal != nil {
		t.Errorf("rad-184 = %+v", over)
	}
	if c, ok := cards["ogn-001-city-promo"]; !ok || c.Variant != "Promo (Chinese)" || c.Name != cards["ogn-001"].Name {
		t.Errorf("ogn-001-city-promo = %+v", c)
	}
	// A plain Chinese-only number must not pass for a base card of the set.
	if c, ok := cards["ogs-020"]; !ok || c.Variant != "Chinese" || c.SetTotal != nil {
		t.Errorf("ogs-020 = %+v", c)
	}
	if c := cards["ogn-001"]; c.Variant != "Standard" || c.ImageURL != "" || !reflect.DeepEqual(c.Finishes, []string{"normal", "foil"}) {
		t.Errorf("the English card changed: %+v", c)
	}
	if c := cards["ogn-001-promo"]; !reflect.DeepEqual(c.Finishes, []string{"foil"}) || c.Variant != "Promo" {
		t.Errorf("the English promo changed: %+v", c)
	}
}

func TestBoxesReadsOnlyTheProductsAskedFor(t *testing.T) {
	list, _ := os.ReadFile("testdata/products.json")
	jinx, _ := os.ReadFile("testdata/product-jinx.json")
	c := client(t, map[string]string{
		"/api/v1/products":                        string(list),
		"/api/v1/products/ogn-champion-deck-jinx": string(jinx),
	})
	var asked []string
	boxes, err := c.Boxes(context.Background(), func(name string) bool {
		asked = append(asked, name)
		return name == "Jinx Champion Deck"
	})
	if err != nil {
		t.Fatal(err)
	}
	// A pre-rift kit has no product of its own on Cardmarket: it is not even asked about.
	if want := []string{"Proving Grounds", "Jinx Champion Deck", "Zed vs Shen Showdown Decks"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked = %q, want %q", asked, want)
	}
	// The unnumbered token of the deck has no key in the catalogue: left out.
	want := []Box{{Name: "Jinx Champion Deck", Lines: []BoxLine{{Key: "ogn-001", Finish: "normal", Qty: 2}, {Key: "ogn-255", Finish: "foil", Qty: 1}}}}
	if !reflect.DeepEqual(boxes, want) {
		t.Errorf("boxes = %+v, want %+v", boxes, want)
	}
}

func TestBoxesRefusesAListWithoutProducts(t *testing.T) {
	c := client(t, map[string]string{"/api/v1/products": `{"items":[]}`})
	if _, err := c.Boxes(context.Background(), func(string) bool { return true }); err == nil {
		t.Error("an empty list means the format changed")
	}
}

func TestAnEnglishCardKeepsOpenRiftsPictureAsASpareOnly(t *testing.T) {
	cards, _ := fetch(t)
	c := cards["ogn-001"]
	// The pictures come from the second source; OpenRift's is there for the cards that one lacks.
	if c.ImageURL != "" || !strings.HasPrefix(c.SpareImageURL, imageBase) || !strings.HasSuffix(c.SpareImageURL, "-full.webp") {
		t.Errorf("picture %q, spare %q", c.ImageURL, c.SpareImageURL)
	}
}

// The printed texts come with the catalogue, one per card and language; a traditional Chinese
// printing brings its text and no card of its own.
func TestTextsByLanguage(t *testing.T) {
	cards, _, extras, err := client(t, nil).Catalogue(context.Background())
	texts := extras.Texts
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]catalogue.Text{}
	for _, x := range texts {
		k := x.Card + "/" + x.Lang
		if _, dup := by[k]; dup {
			t.Fatalf("%s returned twice", k)
		}
		by[k] = x
	}
	if en := by["Annie, Fiery/EN"]; en.Name != "Annie, Fiery" || !strings.HasPrefix(en.Rules, "Your spells and abilities deal 1 Bonus Damage") {
		t.Errorf("EN = %+v", en)
	}
	if tc := by["Annie, Fiery/TC"]; tc.Name != "安妮, 火爆" || !strings.HasPrefix(tc.Rules, "你的法術") {
		t.Errorf("TC = %+v", tc)
	}
	if _, ok := by["Blazing Scorcher/SC"]; !ok {
		t.Error("no simplified Chinese text for Blazing Scorcher")
	}
	// Without the traditional Chinese printing the fixture gives the plain card and its promo.
	n := 0
	for _, c := range cards {
		if c.SetCode == "OGS" && strings.HasPrefix(c.Number, "001") {
			n++
			if c.Variant == "Chinese" {
				t.Errorf("%s is a Chinese card: the traditional Chinese printing must not make one", c.Key)
			}
		}
	}
	if n != 2 {
		t.Errorf("OGS-001 is %d cards, want 2: the traditional Chinese printing is not a card", n)
	}
}

func TestBansOfConstructedPlay(t *testing.T) {
	_, _, extras, err := client(t, nil).Catalogue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !extras.BansKnown || len(extras.Bans) != 1 || extras.Bans[0] != (catalogue.Ban{Card: "Annie, Fiery", Since: "2026-11-23", Reason: "Too strong."}) {
		t.Errorf("bans = %+v (known %v), want Annie alone: the other ban is for 2v2 only", extras.Bans, extras.BansKnown)
	}
}
