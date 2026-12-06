package api

import (
	"context"
	"testing"

	"riftbound/internal/catalogue"
)

func newDeck(t *testing.T, c *client) string {
	t.Helper()
	var made M
	if code := c.do("POST", "/api/decks", M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "main", "qty": 3}}}, &made); code != 200 {
		t.Fatalf("deck: %d", code)
	}
	return itoa(int(made["id"].(float64)))
}

func TestDeckNotesSurviveASaveThatDoesNotCarryThem(t *testing.T) {
	c, _ := start(t)
	id := newDeck(t, c)
	body := M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "main", "qty": 3}}, "notes": "Garder la main à 2 unités.", "cardNotes": M{"Card 001": "jamais au tour 1"}}
	if code := c.do("PUT", "/api/decks/"+id, body, nil); code != 200 {
		t.Fatalf("save: %d", code)
	}
	// An older screen saves the list without the notes: they stay.
	c.do("PUT", "/api/decks/"+id, M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "main", "qty": 2}}}, nil)
	var decks []deckJSON
	c.do("GET", "/api/decks", nil, &decks)
	if len(decks) != 1 || decks[0].Notes == nil || *decks[0].Notes != "Garder la main à 2 unités." || (*decks[0].CardNotes)["Card 001"] != "jamais au tour 1" || decks[0].Cards[0].Qty != 2 {
		t.Errorf("deck = %+v", decks)
	}
}

func TestDeckVersionsKeepTheListAsItWas(t *testing.T) {
	c, _ := start(t)
	id := newDeck(t, c)
	if code := c.do("POST", "/api/decks/"+id+"/versions", M{"label": "avant le tournoi"}, nil); code != 200 {
		t.Fatalf("version: %d", code)
	}
	c.do("PUT", "/api/decks/"+id, M{"name": "Fury", "legend": "tst-009", "cards": []M{{"key": "tst-001", "zone": "main", "qty": 1}}}, nil)
	var versions []versionJSON
	c.do("GET", "/api/deck-versions", nil, &versions)
	if len(versions) != 1 || versions[0].Label != "avant le tournoi" || versions[0].Legend != "tst-009" || len(versions[0].Cards) != 1 || versions[0].Cards[0].Qty != 3 || versions[0].SavedAt == "" {
		t.Fatalf("versions = %+v", versions)
	}
	if code := c.do("POST", "/api/decks/999/versions", M{}, nil); code != 404 {
		t.Errorf("version of an unknown deck: %d", code)
	}
	c.do("DELETE", "/api/deck-versions/"+itoa(int(versions[0].ID)), nil, nil)
	c.do("GET", "/api/deck-versions", nil, &versions)
	if len(versions) != 0 {
		t.Error("version not deleted")
	}
}

func TestReservePlansByOpponent(t *testing.T) {
	c, _ := start(t)
	id := newDeck(t, c)
	plan := M{"opponent": "Kai'Sa", "ins": []M{{"name": "Card 002", "qty": 2}}, "outs": []M{{"name": "Card 001", "qty": 2}}, "note": "ils jouent lent"}
	if code := c.do("PUT", "/api/decks/"+id+"/plans", plan, nil); code != 200 {
		t.Fatalf("plan: %d", code)
	}
	plan["note"] = "en fait non"
	c.do("PUT", "/api/decks/"+id+"/plans", plan, nil)
	if code := c.do("PUT", "/api/decks/"+id+"/plans", M{"opponent": " "}, nil); code != 400 {
		t.Errorf("a plan against nobody: %d", code)
	}
	var plans []planJSON
	c.do("GET", "/api/deck-plans", nil, &plans)
	if len(plans) != 1 || plans[0].Opponent != "Kai'Sa" || plans[0].Note != "en fait non" || len(plans[0].Ins) != 1 || plans[0].Ins[0].Qty != 2 || plans[0].Outs[0].Name != "Card 001" {
		t.Fatalf("plans = %+v", plans)
	}
	c.do("DELETE", "/api/decks/"+id+"/plans?opponent=Kai%27Sa", nil, nil)
	c.do("GET", "/api/deck-plans", nil, &plans)
	if len(plans) != 0 {
		t.Error("plan not deleted")
	}
}

func TestMatchesOutliveTheirDeck(t *testing.T) {
	c, _ := start(t)
	id := newDeck(t, c)
	var made M
	if code := c.do("POST", "/api/games", M{"deckId": made_id(id), "opponent": "Kai'Sa", "wins": 2, "losses": 1, "first": "me", "event": "Nexus Night"}, &made); code != 200 {
		t.Fatalf("game: %d", code)
	}
	if code := c.do("POST", "/api/games", M{"deckId": made_id(id), "wins": -1}, nil); code != 400 {
		t.Errorf("a negative score: %d", code)
	}
	if code := c.do("POST", "/api/games", M{"deckId": made_id(id), "wins": 1, "first": "nobody"}, nil); code != 400 {
		t.Errorf("an unknown first player: %d", code)
	}
	gid := itoa(int(made["id"].(float64)))
	if code := c.do("PUT", "/api/games/"+gid, M{"deckId": made_id(id), "opponent": "Kai'Sa", "wins": 2, "losses": 0, "first": "them", "playedOn": "2026-12-01"}, nil); code != 200 {
		t.Fatalf("edit: %d", code)
	}
	c.do("DELETE", "/api/decks/"+id, nil, nil)
	var games []gameJSON
	c.do("GET", "/api/games", nil, &games)
	if len(games) != 1 || games[0].DeckID != nil || games[0].DeckName != "Fury" || games[0].Losses != 0 || games[0].First != "them" || games[0].PlayedOn != "2026-12-01" {
		t.Fatalf("games = %+v", games)
	}
	c.do("DELETE", "/api/games/"+gid, nil, nil)
	c.do("GET", "/api/games", nil, &games)
	if len(games) != 0 {
		t.Error("game not deleted")
	}
}

func made_id(id string) int {
	n := 0
	for _, ch := range id {
		n = n*10 + int(ch-'0')
	}
	return n
}

func TestBannedCards(t *testing.T) {
	c, s := start(t)
	ctx := context.Background()
	if err := catalogue.ImportBans(ctx, s.DB, []catalogue.Ban{{Card: "Card 001", Since: "2026-11-23", Reason: "Too strong."}}, true); err != nil {
		t.Fatal(err)
	}
	// A source that says nothing of bans leaves the list; one that speaks replaces it.
	catalogue.ImportBans(ctx, s.DB, nil, false)
	var bans map[string]struct{ Since, Reason string }
	c.do("GET", "/api/bans", nil, &bans)
	if len(bans) != 1 || bans["Card 001"].Since != "2026-11-23" || bans["Card 001"].Reason != "Too strong." {
		t.Fatalf("bans = %+v", bans)
	}
	catalogue.ImportBans(ctx, s.DB, nil, true)
	bans = nil
	c.do("GET", "/api/bans", nil, &bans)
	if len(bans) != 0 {
		t.Errorf("an unbanned card stays banned: %+v", bans)
	}
}
