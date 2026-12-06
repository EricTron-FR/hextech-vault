import { describe, expect, it } from "vitest";
import type { Card, Deck, Finish } from "./api";
import { matches, shiny, cardValue, deckLines, printingsOf, withPrinting, missingText, owned, ownedOf, refFinish, tradeList, dayDelta } from "./derive";
import { pageCount, pocketsOf } from "./binder";
import { money, pct, shortDay, signed } from "./format";

const fin = (finish: "normal" | "foil", price: number | null, own: Finish["own"] = {}, prev: number | null = null): Finish => ({
  id: Math.random(), finish, price, low: price === null ? null : price - 10, prev, carried: false, suspect: false, linked: true, manual: null, own,
});
const card = (key: string, name: string, finishes: Finish[], extra: Partial<Card> = {}): Card => ({
  key, set: key.split("-")[0].toUpperCase(), number: key.split("-")[1], n: parseInt(key.split("-")[1]), name, type: "Unit", supertype: "",
  rarity: "Common", domains: ["Fury"], energy: 1, might: 1, power: null, variant: "Standard", base: true, baseFinish: "normal",
  off: false, img: "", thumb: "", finishes, ...extra,
});

describe("stock and value", () => {
  const c = card("ogn-001", "Scorcher", [fin("normal", 100, { EN: 2, FR: 1 }, 80), fin("foil", 500, { EN: 1 })]);
  it("counts every finish and language", () => {
    expect(owned(c)).toBe(4);
    expect(ownedOf(c.finishes[0])).toBe(3);
  });
  it("values each copy at its finish's quote", () => expect(cardValue(c)).toBe(3 * 100 + 500));
  it("uses the reference finish, or the only one printed", () => {
    expect(refFinish(c)?.finish).toBe("normal");
    expect(refFinish(card("ogn-255", "Ahri", [fin("foil", 900)], { baseFinish: "normal" }))?.finish).toBe("foil");
  });
  it("a card without any quote is worth 0, not NaN", () => expect(cardValue(card("ogn-002", "X", [fin("normal", null, { EN: 3 })]))).toBe(0));
  it("day change is on owned copies only, and needs both readings", () => {
    expect(dayDelta(c)).toBe(3 * 20);
    expect(dayDelta(card("ogn-003", "Y", [fin("normal", 100, {}, 50)]))).toBe(0);
  });
});

describe("missing list", () => {
  it("lists the base cards not owned, in order, ready to paste", () => {
    const cards = [
      card("ogn-002", "Two", [fin("normal", 10)]),
      card("ogn-001", "One", [fin("normal", 10, { EN: 1 })]),
      card("ogn-007a", "Alt", [fin("foil", 10)], { base: false }),
      card("ogn-010", "Ten", [fin("normal", 10)]),
    ];
    expect(missingText(cards)).toBe("OGN-002 Two\nOGN-010 Ten");
  });
});

describe("trade list", () => {
  it("keeps the dearest copies and offers the rest", () => {
    const c = card("ogn-001", "Scorcher", [fin("normal", 100, { EN: 2, FR: 1 }), fin("foil", 500, { EN: 1 })]);
    const t = tradeList([c], 1);
    expect(t.map((x) => [x.finish, x.lang, x.qty])).toEqual([["normal", "EN", 2], ["normal", "FR", 1]]);
    expect(tradeList([c], 3).reduce((n, x) => n + x.qty, 0)).toBe(1);
    expect(tradeList([c], 4)).toEqual([]);
  });
});

describe("deck", () => {
  it("counts any printing of the same name and prices what is left at the cheapest offer", () => {
    const cards = [
      card("ogn-001", "Scorcher", [fin("normal", 100, { EN: 1 })]),
      card("ogn-001a", "Scorcher", [fin("foil", 900, { EN: 1 })], { base: false }),
      card("ogn-002", "Bolt", [fin("normal", 50), fin("foil", 300)]),
    ];
    const deck: Deck = { id: 1, name: "d", legend: "", cards: [{ key: "ogn-001", zone: "main", qty: 3 }, { key: "ogn-002", zone: "main", qty: 2 }, { key: "gone-1", zone: "side", qty: 1 }] };
    const lines = deckLines(deck, cards);
    expect(lines.map((l) => [l.name, l.owned, l.missing, l.cost])).toEqual([["Scorcher", 2, 1, 90], ["Bolt", 0, 2, 80], ["gone-1", 0, 1, 0]]);
  });
});

describe("the printing shown in a deck", () => {
  const cards = [
    card("ogn-001a", "Scorcher", [fin("foil", 900)], { base: false, variant: "Alt Art" }),
    card("ogn-001", "Scorcher", [fin("normal", 100)]),
    card("ogn-301", "Scorcher", [fin("foil", 5000)], { base: false, variant: "Overnumbered" }),
    card("ogn-002", "Bolt", [fin("normal", 50)]),
    card("ogn-t01", "Scorcher", [fin("normal", 1)], { base: false, supertype: "Token" }),
  ];
  it("lists every printing of the name, the plain one first, tokens left out", () => {
    expect(printingsOf(cards[1], cards).map((c) => c.key)).toEqual(["ogn-001", "ogn-001a", "ogn-301"]);
    expect(printingsOf(cards[3], cards).map((c) => c.key)).toEqual(["ogn-002"]);
  });
  it("swaps a printing everywhere in the deck and keeps the counts", () => {
    const deck: Deck = { id: 1, name: "d", legend: "ogn-002", cards: [
      { key: "ogn-001", zone: "main", qty: 2 }, { key: "ogn-001a", zone: "main", qty: 1 }, { key: "ogn-001", zone: "side", qty: 1 }, { key: "ogn-002", zone: "main", qty: 3 },
    ] };
    const next = withPrinting(deck, "ogn-001", "ogn-001a");
    expect(next.cards).toEqual([{ key: "ogn-001a", zone: "main", qty: 3 }, { key: "ogn-001a", zone: "side", qty: 1 }, { key: "ogn-002", zone: "main", qty: 3 }]);
    expect(next.legend).toBe("ogn-002");
    expect(withPrinting(deck, "ogn-002", "ogn-301").legend).toBe("ogn-301");
  });
  it("can swap in one zone only", () => {
    const deck: Deck = { id: 1, name: "d", legend: "", cards: [{ key: "ogn-001", zone: "champion", qty: 1 }, { key: "ogn-001", zone: "main", qty: 2 }] };
    expect(withPrinting(deck, "ogn-001", "ogn-301", "champion").cards).toEqual([{ key: "ogn-301", zone: "champion", qty: 1 }, { key: "ogn-001", zone: "main", qty: 2 }]);
  });
});

describe("format", () => {
  const nb = (s: string) => s.replace(/[  ]/g, " ");
  it("writes euros the French way", () => {
    expect(nb(money(123456))).toBe("1 234,56 €");
    expect(money(null)).toBe("—");
    expect(nb(signed(1234))).toBe("+12,34 €");
    expect(nb(signed(-50))).toBe("−0,50 €");
    expect(nb(signed(0))).toBe("0,00 €");
  });
  it("writes percentages with a sign", () => {
    expect(nb(pct(0.018))).toBe("+1,8 %");
    expect(nb(pct(-0.06))).toBe("−6,0 %");
  });
  it("writes days", () => {
    expect(shortDay("2026-12-05", new Date(2026, 11, 6))).toBe("5 déc.");
    expect(shortDay("2025-10-31", new Date(2026, 11, 6))).toBe("31 oct. 2025");
  });
});

describe("a card shown as a foil", () => {
  it("is one owned in foil", () => expect(shiny(card("ogn-001", "A", [fin("normal", 100, { EN: 1 }), fin("foil", 500, { FR: 1 })]))).toBe(true));
  it("not one owned in normal only, even if a foil exists", () => expect(shiny(card("ogn-001", "A", [fin("normal", 100, { EN: 1 }), fin("foil", 500)]))).toBe(false));
  it("is one printed in foil alone, owned or not", () => expect(shiny(card("ogn-255", "Ahri", [fin("foil", 900)]))).toBe(true));
  it("not one that is not owned and exists in normal", () => expect(shiny(card("ogn-001", "A", [fin("normal", 100), fin("foil", 500)]))).toBe(false));
});

describe("pages of a binder of any size", () => {
  it("counts sixteen pockets a page when told so", () => {
    expect(pageCount(17, 16)).toBe(2);
    expect(pocketsOf(["a", "b"], 0, 4)).toEqual(["a", "b", null, null]);
  });
});

describe("search by the key shown in a list", () => {
  const rune = card("ven-r05-promo", "Chaos Rune", [fin("foil", 97)], { set: "VEN", number: "R05" });
  it("finds a promo by its whole key", () => expect(matches(rune, "ven-r05-promo")).toBe(true));
  it("and still by its number", () => expect(matches(rune, "VEN-R05")).toBe(true));
});
