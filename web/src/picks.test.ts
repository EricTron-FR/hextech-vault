import { describe, expect, it } from "vitest";
import type { Card, Finish } from "./api";
import { budgetPick, sortCards, topOwned, tradeBalance, wishText } from "./picks";

const fin = (finish: "normal" | "foil", price: number | null, own: Finish["own"] = {}): Finish => ({
  id: Math.random(), finish, price, low: price === null ? null : price - 10, prev: null, carried: false, suspect: false, linked: true, manual: null, own,
});
const card = (key: string, name: string, finishes: Finish[], extra: Partial<Card> = {}): Card => ({
  key, set: key.split("-")[0].toUpperCase(), number: key.split("-")[1], n: parseInt(key.split("-")[1]), name, type: "Unit", supertype: "",
  rarity: "Common", domains: ["Fury"], energy: 1, might: 1, power: null, variant: "Standard", base: true, baseFinish: "normal",
  off: false, img: "", thumb: "", finishes, ...extra,
});

const cards = [
  card("ogn-001", "Cheap", [fin("normal", 60)]), // low 50
  card("ogn-002", "Dear", [fin("normal", 910)]), // low 900
  card("ogn-003", "Owned", [fin("normal", 30, { EN: 1 })]),
  card("ogn-004", "Mid", [fin("normal", 210)]), // low 200
  card("ogn-005", "Unpriced", [fin("normal", null)]),
  card("ogn-006a", "Alt", [fin("foil", 20)], { base: false }),
];

describe("budgetPick", () => {
  it("takes the cheapest missing base cards while the money lasts", () => {
    const r = budgetPick(cards, 300);
    expect(r.picked.map((c) => c.key)).toEqual(["ogn-001", "ogn-004"]);
    expect(r.spent).toBe(250);
    expect(r.left).toBe(1); // the dear one; the unpriced one cannot be bought at any budget
  });
  it("buys nothing with nothing", () => expect(budgetPick(cards, 0).picked).toEqual([]));
});

describe("sortCards", () => {
  it("orders by reference price, cards without a price last either way", () => {
    expect(sortCards(cards.slice(0, 5), "priceUp").map((c) => c.key)).toEqual(["ogn-003", "ogn-001", "ogn-004", "ogn-002", "ogn-005"]);
    expect(sortCards(cards.slice(0, 5), "priceDown").map((c) => c.key)).toEqual(["ogn-002", "ogn-004", "ogn-001", "ogn-003", "ogn-005"]);
  });
  it("orders by value owned", () => {
    const a = card("ogn-010", "A", [fin("normal", 100, { EN: 3 })]);
    const b = card("ogn-011", "B", [fin("normal", 250, { EN: 1 })]);
    expect(sortCards([b, a], "value").map((c) => c.key)).toEqual(["ogn-010", "ogn-011"]);
  });
});

describe("topOwned", () => {
  it("lists owned finishes by unit price", () => {
    const a = card("ogn-010", "A", [fin("normal", 100, { EN: 3 }), fin("foil", 900, { FR: 1 })]);
    const b = card("ogn-011", "B", [fin("normal", 250, { EN: 1 }), fin("foil", 5000)]);
    expect(topOwned([a, b], 2).map((t) => [t.card.key, t.finish, t.qty, t.price])).toEqual([["ogn-010", "foil", 1, 900], ["ogn-011", "normal", 1, 250]]);
  });
});

describe("tradeBalance", () => {
  it("sums each side and says who gains", () => {
    const byKey = new Map(cards.map((c) => [c.key, c]));
    const r = tradeBalance([{ key: "ogn-003", finish: "normal", qty: 2 }], [{ key: "ogn-004", finish: "normal", qty: 1 }, { key: "ogn-005", finish: "normal", qty: 1 }], byKey);
    expect(r).toEqual({ give: 60, get: 210, diff: 150, unpriced: 1 });
  });
});

describe("wishText", () => {
  it("reads a pasted list into wishes, merging repeated names", () => {
    const r = wishText("2 Cheap\nMid\n1x cheap\nNowhere Man", cards);
    expect(r.wishes).toEqual([{ key: "ogn-001", qty: 3 }, { key: "ogn-004", qty: 1 }]);
    expect(r.unknown).toEqual(["Nowhere Man"]);
  });
});

import { breakdown } from "./picks";

describe("breakdown", () => {
  const owned = [
    card("ogn-001", "A", [fin("normal", 100, { EN: 2 }), fin("foil", 400, { EN: 1 })], { rarity: "Rare", domains: ["Fury", "Mind"] }),
    card("ven-002", "B", [fin("normal", 300, { FR: 1 })], { rarity: "Common", domains: ["Fury"] }),
    card("ven-003", "C", [fin("normal", 900)]), // not owned
  ];
  it("splits the value owned by set, largest first", () =>
    expect(breakdown(owned, "set")).toEqual([{ label: "OGN", cents: 600, copies: 3 }, { label: "VEN", cents: 300, copies: 1 }]));
  it("splits by finish", () =>
    expect(breakdown(owned, "finish")).toEqual([{ label: "Non-foil", cents: 500, copies: 3 }, { label: "Foil", cents: 400, copies: 1 }]));
  it("shares a card between its domains so that the total stays the collection's", () => {
    const r = breakdown(owned, "domain");
    expect(r).toEqual([{ label: "Fury", cents: 600, copies: 2.5 }, { label: "Mind", cents: 300, copies: 1.5 }]);
  });
});

import { cardmarketText } from "./picks";

it("a list for Cardmarket is one line per name: quantity then name", () => {
  expect(cardmarketText([{ qty: 1, name: "Charm" }, { qty: 2, name: "Kai'Sa, Survivor" }, { qty: 1, name: "Charm" }, { qty: 0, name: "Nothing" }])).toBe("2 Charm\n2 Kai'Sa, Survivor");
  expect(cardmarketText([{ qty: 1, name: "Kai\u2019Sa, Survivor" }])).toBe("1 Kai'Sa, Survivor"); // Cardmarket writes straight apostrophes
  expect(cardmarketText([])).toBe("");
});
