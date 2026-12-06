package rifthunt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"riftbound/internal/catalogue"
)

func client(t *testing.T, body string, status int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bulk/cards" {
			http.NotFound(w, r)
			return
		}
		if status != 0 {
			http.Error(w, "down", status)
			return
		}
		if body != "" {
			w.Write([]byte(body))
			return
		}
		b, _ := os.ReadFile("testdata/cards.json")
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL}
}

func cards(t *testing.T) []Card {
	t.Helper()
	cs, err := client(t, "", 0).Cards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func find(t *testing.T, cs []Card, key string) Card {
	t.Helper()
	for _, c := range cs {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("no card %s", key)
	return Card{}
}

func intp(n int) *int { return &n }

func TestCardsDecode(t *testing.T) {
	cs := cards(t)
	if len(cs) != 12 {
		t.Fatalf("%d cards, want 12", len(cs))
	}
	c := find(t, cs, "ogn-303*")
	if c.SetCode != "OGN" || c.Number != "303*" || c.Total == nil || *c.Total != 298 || c.CardmarketID == nil || *c.CardmarketID != 847508 ||
		c.Variant != "signature" || !reflect.DeepEqual(c.Finishes, []string{"foil"}) || c.ImageURL == "" || c.Name == "" || c.Rarity != "Showcase" {
		t.Errorf("ogn-303* = %+v", c)
	}
	if r := find(t, cs, "rad-r01"); r.Number != "r01" || r.Total != nil || r.SetCode != "RAD" {
		t.Errorf("rad-r01 = %+v (an id without a total)", r)
	}
	if tok := find(t, cs, "ogn-271"); tok.Finishes != nil || tok.CardmarketID == nil || *tok.CardmarketID != 847471 {
		t.Errorf("ogn-271 = %+v", tok)
	}
}

func TestCardsErrors(t *testing.T) {
	if _, err := client(t, "", 503).Cards(context.Background()); err == nil {
		t.Error("HTTP 503: want an error")
	}
	if _, err := client(t, `{"items":[]}`, 0).Cards(context.Background()); err == nil {
		t.Error("another shape: want an error")
	}
	if _, err := client(t, `{"cards":[{"name":"x"}]}`, 0).Cards(context.Background()); err == nil {
		t.Error("card without an id: want an error")
	}
}

func or(key, set, number string, cm int, variant string) catalogue.Card {
	c := catalogue.Card{Key: key, SetCode: set, Number: number, Name: key, Rarity: "Rare", Variant: variant,
		Finishes: []string{"foil"}, Source: "openrift"}
	if cm != 0 {
		c.CardmarketID = intp(cm)
	}
	return c
}

func merged(t *testing.T, base []catalogue.Card) (map[string]catalogue.Card, MergeStats) {
	t.Helper()
	out, st := Merge(base, cards(t))
	m := map[string]catalogue.Card{}
	for _, c := range out {
		if _, dup := m[c.Key]; dup {
			t.Fatalf("key %s twice after merge", c.Key)
		}
		m[c.Key] = c
	}
	return m, st
}

func TestMergeCrossChecksCardmarketIDs(t *testing.T) {
	m, st := merged(t, []catalogue.Card{
		or("ogn-255", "OGN", "255", 847455, "Standard"),     // both agree
		or("ogn-303", "OGN", "303", 111111, "Overnumbered"), // they disagree
		or("ogn-303*", "OGN", "303*", 0, "Overnumbered"),    // only RiftHunt knows
		or("ogn-001", "OGN", "001", 845712, "Standard"),
	})
	if c := m["ogn-255"]; c.CardmarketID == nil || *c.CardmarketID != 847455 {
		t.Errorf("agreeing sources: %+v", c.CardmarketID)
	}
	if c := m["ogn-303"]; c.CardmarketID != nil {
		t.Errorf("diverging sources must leave the card unattached, got %d", *c.CardmarketID)
	}
	if c := m["ogn-303*"]; c.CardmarketID == nil || *c.CardmarketID != 847508 {
		t.Errorf("RiftHunt should fill the missing id, got %v", c.CardmarketID)
	}
	if st.Agree != 2 || st.Diverged != 1 || st.Filled != 1 {
		t.Errorf("stats = %+v", st)
	}
	if len(st.DivergedKeys) != 1 || st.DivergedKeys[0] != "ogn-303" {
		t.Errorf("DivergedKeys = %v", st.DivergedKeys)
	}
}

func TestMergeAddsImages(t *testing.T) {
	m, _ := merged(t, []catalogue.Card{
		or("ogn-255", "OGN", "255", 847455, "Standard"),
		or("ogn-255-promo", "OGN", "255", 855678, "Promo"),
		or("ogn-999", "OGN", "999", 0, "Standard"),
	})
	if m["ogn-255"].ImageURL == "" {
		t.Error("ogn-255 should take RiftHunt's image")
	}
	// A promo printing has no RiftHunt card of its own: it borrows the art of its number,
	// but is never cross-checked against the base printing's product.
	if p := m["ogn-255-promo"]; p.ImageURL != m["ogn-255"].ImageURL || *p.CardmarketID != 855678 {
		t.Errorf("promo = image %q cardmarket %v", p.ImageURL, p.CardmarketID)
	}
	if m["ogn-999"].ImageURL != "" {
		t.Error("a card RiftHunt does not know gets no image")
	}
}

func TestMergeAddsCardsOnlyRiftHuntKnows(t *testing.T) {
	m, st := merged(t, []catalogue.Card{or("ogn-001", "OGN", "001", 845712, "Standard"), or("sfd-001", "SFD", "001", 0, "Standard")})
	tok, ok := m["ogn-271"]
	if !ok || tok.Source != "rifthunt" || tok.SetCode != "OGN" || tok.Number != "271" || tok.NumberInt == nil || *tok.NumberInt != 271 ||
		tok.Variant != "Standard" || !reflect.DeepEqual(tok.Finishes, []string{"normal"}) || *tok.CardmarketID != 847471 ||
		tok.SetTotal == nil || *tok.SetTotal != 298 || tok.ImageURL == "" {
		t.Errorf("ogn-271 = %+v (found %v)", tok, ok)
	}
	if alt := m["ogn-007a"]; !alt.AlternateArt || alt.Variant != "Alt Art" {
		t.Errorf("ogn-007a = %+v", alt)
	}
	if sig := m["ogn-303*"]; !sig.Signature || !sig.Overnumbered || sig.Variant != "Overnumbered" {
		t.Errorf("ogn-303* = %+v", sig)
	}
	if _, ok := m["sfd-t03"]; !ok {
		t.Error("sfd-t03 should be added: SFD is a set the main source lists")
	}
	// OPP is a set the main source does not have (its promos live under their own number),
	// and opp-255 comes twice: both reasons to leave it out.
	for key, c := range m {
		if c.SetCode == "OPP" || c.SetCode == "RAD" || c.SetCode == "OGS" {
			t.Errorf("%s (%s) should not be added: its set is unknown to the main source", key, c.SetCode)
		}
	}
	if st.Added != 6 {
		t.Errorf("Added = %d, want 6 (the OGN and SFD cards of the fixture missing from the base list)", st.Added)
	}
}

// One card that the two sources number differently ("005" here, "005*" there) is one card, not two:
// it keeps RiftHunt's number, the one its Cardmarket product and picture hang on.
func TestMergeTakesOneCardNumberedTwoWaysAsOne(t *testing.T) {
	id := 920112
	base := []catalogue.Card{
		{Key: "kda-005", SetCode: "KDA", Number: "005", Name: "Packed Amphitheater", Variant: "Standard", Finishes: []string{"foil"}, Source: "openrift"},
		{Key: "ogn-303", SetCode: "OGN", Number: "303", Name: "Ahri, Nine-Tailed Fox", Source: "openrift"},
		{Key: "ogn-303*", SetCode: "OGN", Number: "303*", Name: "Ahri, Nine-Tailed Fox", Source: "openrift"},
		{Key: "ogn-007", SetCode: "OGN", Number: "007", Name: "Fury Rune", Source: "openrift"},
	}
	extra := []Card{
		{Key: "kda-005*", SetCode: "KDA", Number: "005*", Name: "Packed Amphitheater", CardmarketID: &id, ImageURL: "https://img/kda-005s"},
		{Key: "ogn-303", SetCode: "OGN", Number: "303", Name: "Nine-Tailed Fox"},
		{Key: "ogn-303*", SetCode: "OGN", Number: "303*", Name: "Nine-Tailed Fox"},
		{Key: "ogn-007*", SetCode: "OGN", Number: "007*", Name: "Something Else"},
	}
	out, _ := Merge(base, extra)
	m := map[string]catalogue.Card{}
	for _, c := range out {
		m[c.Key] = c
	}
	if _, twice := m["kda-005"]; twice {
		t.Error("kda-005 and kda-005* are the same card: one should remain")
	}
	if c := m["kda-005*"]; c.Number != "005*" || c.CardmarketID == nil || *c.CardmarketID != id || c.ImageURL == "" || c.Source != "openrift" {
		t.Errorf("the card kept = %+v", c)
	}
	// Two cards that both sources tell apart stay two, and so do two cards of different names.
	for _, k := range []string{"ogn-303", "ogn-303*", "ogn-007", "ogn-007*"} {
		if _, ok := m[k]; !ok {
			t.Errorf("%s should still be there", k)
		}
	}
}
