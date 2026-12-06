import { describe, expect, it } from "vitest";
import type { Card, Deck, DeckCard, Game } from "./api";
import { diffLists, legality, record, sharedCards } from "./deckcheck";

const card = (key: string, name: string, type = "Unit", domains = ["Fury"], supertype = "", own = 0) =>
  ({ key, name, type, supertype, domains, energy: 2, finishes: [{ name: "normal", own: { EN: own }, price: 100, low: 100 }] }) as unknown as Card;
const filler = Array.from({ length: 13 }, (_, i) => card(`u-${i}`, `Unit ${i}`));
const cards = [
  card("leg", "Rek’Sai, Void Burrower", "Legend", ["Fury", "Order"]),
  card("champ", "Rek’Sai, Breacher", "Unit", ["Fury"], "Champion"),
  card("other-champ", "Jinx, Demolitionist", "Unit", ["Fury"], "Champion"),
  card("calm", "Meditation", "Spell", ["Calm"]),
  card("rune-f", "Fury Rune", "Rune", ["Fury"], "Basic"),
  card("rune-o", "Order Rune", "Rune", ["Order"], "Basic"),
  card("rune-c", "Calm Rune", "Rune", ["Calm"], "Basic"),
  card("bf-1", "Arena", "Battlefield", []),
  card("bf-2", "Bridge", "Battlefield", []),
  card("bf-3", "Citadel", "Battlefield", []),
  card("bf-1b", "Arena", "Battlefield", []),
  ...filler,
];
const line = (key: string, zone: DeckCard["zone"], qty: number): DeckCard => ({ key, zone, qty });
const legal = (): Deck => ({
  id: 1,
  name: "Rek'Sai",
  legend: "leg",
  cards: [line("champ", "champion", 1), ...filler.map((c) => line(c.key, "main", 3)), line("rune-f", "runes", 6), line("rune-o", "runes", 6), line("bf-1", "battlefield", 1), line("bf-2", "battlefield", 1), line("bf-3", "battlefield", 1)],
});
const codes = (d: Deck, bans = {}) => legality(d, cards, bans).map((i) => i.code);

describe("is the deck legal", () => {
  it("a full deck in its legend's domains is", () => expect(codes(legal())).toEqual([]));
  it("needs a legend and a chosen champion of that legend", () => {
    expect(codes({ ...legal(), legend: "" })).toContain("legend");
    const d = legal();
    expect(codes({ ...d, cards: d.cards.filter((c) => c.zone !== "champion") })).toEqual(expect.arrayContaining(["champion", "main"]));
    expect(codes({ ...d, cards: d.cards.map((c) => (c.zone === "champion" ? line("other-champ", "champion", 1) : c)) })).toEqual(["champion-legend"]);
  });
  it("counts 40 cards with the champion, 12 runes, 3 battlefields, 10 in reserve at most", () => {
    const d = legal();
    expect(codes({ ...d, cards: [...d.cards, line("champ", "main", 1)] })).toEqual(["main"]);
    expect(codes({ ...d, cards: d.cards.map((c) => (c.key === "rune-o" ? { ...c, qty: 5 } : c)) })).toEqual(["runes"]);
    expect(codes({ ...d, cards: d.cards.filter((c) => c.key !== "bf-3") })).toEqual(["battlefields"]);
    expect(codes({ ...d, cards: [...d.cards, ...filler.slice(0, 11).map((c) => line(c.key, "side", 1))] })).toEqual(["side", "copies"]);
  });
  it("refuses a fourth copy, the reserve included, and two battlefields of one name", () => {
    const d = legal();
    const four = legality({ ...d, cards: [...d.cards, line("u-0", "side", 1)] }, cards, {});
    expect(four.map((i) => i.code)).toEqual(["copies"]);
    expect(four[0].names).toEqual(["Unit 0"]);
    expect(codes({ ...d, cards: d.cards.map((c) => (c.key === "bf-2" ? line("bf-1b", "battlefield", 1) : c)) })).toEqual(["battlefield-twice"]);
  });
  it("keeps cards and runes within the legend's domains", () => {
    const d = legal();
    const swapped = { ...d, cards: d.cards.map((c) => (c.key === "u-0" ? line("calm", "main", 3) : c.key === "rune-o" ? line("rune-c", "runes", 6) : c)) };
    const issues = legality(swapped, cards, {});
    expect(issues.map((i) => i.code)).toEqual(["domains", "rune-domains"]);
    expect(issues[0].names).toEqual(["Meditation"]);
  });
  it("names the banned cards", () => {
    const issues = legality(legal(), cards, { "Unit 3": { since: "2026-11-23", reason: "Too strong." }, Arena: { since: "2026-11-23", reason: "" } });
    expect(issues.map((i) => i.code)).toEqual(["banned"]);
    expect(issues[0].names).toEqual(["Arena", "Unit 3"]);
  });
});

describe("cards several decks ask for", () => {
  it("adds up what each deck needs against what is owned", () => {
    const own = [card("a", "Falling Star", "Spell", ["Fury"], "", 3), card("a2", "Falling Star", "Spell", ["Fury"], "", 1), card("b", "Cleave", "Spell", ["Fury"], "", 6), card("c", "Solo", "Spell", ["Fury"], "", 0)];
    const decks: Deck[] = [
      { id: 1, name: "A", legend: "", cards: [line("a", "main", 3), line("b", "main", 3), line("c", "main", 2)] },
      { id: 2, name: "B", legend: "", cards: [line("a2", "main", 2), line("a", "side", 1), line("b", "main", 3)] },
    ];
    expect(sharedCards(decks, own)).toEqual([{ name: "Falling Star", key: "a", owned: 4, needed: 6, short: 2, decks: [{ id: 1, name: "A", qty: 3 }, { id: 2, name: "B", qty: 3 }] }]);
  });
});

describe("comparing two lists", () => {
  it("tells what came in and what went out, by name and part of the deck", () => {
    const before = [line("u-0", "main", 3), line("u-1", "main", 2), line("champ", "champion", 1), line("u-2", "side", 1)];
    const after = [line("u-0", "main", 2), line("u-3", "main", 2), line("champ", "main", 1), line("u-2", "side", 1)];
    expect(diffLists(before, after, cards)).toEqual([
      { name: "Unit 3", part: "main", delta: 2 },
      { name: "Unit 0", part: "main", delta: -1 },
      { name: "Unit 1", part: "main", delta: -2 },
    ]);
  });
});

describe("the record of matches", () => {
  const g = (opponent: string, wins: number, losses: number, first: Game["first"] = "") => ({ id: 0, deckId: 1, deckName: "A", playedOn: "2026-12-01", opponent, wins, losses, first, event: "", note: "" });
  it("counts matches won, lost and drawn, by opponent and by who started", () => {
    const r = record([g("Kai'Sa", 2, 1, "me"), g("Kai'Sa", 0, 2, "them"), g("Jinx", 2, 0, "me"), g("Jinx", 1, 1)]);
    expect(r.total).toEqual({ played: 4, won: 2, lost: 1, drawn: 1, rate: 2 / 3 });
    expect(r.byOpponent.map((o) => [o.opponent, o.played, o.won, o.lost])).toEqual([["Jinx", 2, 1, 0], ["Kai'Sa", 2, 1, 1]]);
    expect(r.first.me).toEqual({ played: 2, won: 2, lost: 0, drawn: 0, rate: 1 });
    expect(r.first.them.rate).toBe(0);
  });
  it("has no rate without a decided match", () => expect(record([]).total.rate).toBeNull());
});
