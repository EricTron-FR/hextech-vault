import { describe, expect, it } from "vitest";
import { atLeastOne, mulligan, odds, shuffled } from "./hand";

describe("atLeastOne", () => {
  it("is the chance of seeing a card among the first ones drawn", () => {
    expect(atLeastOne(39, 3, 4)).toBeCloseTo(1 - (36 * 35 * 34 * 33) / (39 * 38 * 37 * 36), 10);
    expect(atLeastOne(39, 0, 4)).toBe(0);
    expect(atLeastOne(10, 3, 8)).toBe(1); // only seven other cards: one copy is certain
    expect(atLeastOne(4, 1, 9)).toBe(1); // more drawn than the deck holds
  });
});

describe("shuffled", () => {
  it("keeps every card, in an order set by the dice", () => {
    const deck = ["a", "b", "c", "d"];
    const out = shuffled(deck, () => 0);
    expect([...out].sort()).toEqual(deck);
    expect(out).not.toEqual(deck);
    expect(deck).toEqual(["a", "b", "c", "d"]);
  });
});

describe("mulligan", () => {
  it("sends the cards set aside under the deck and draws as many", () => {
    // hand = first four; the two set aside are replaced by the next two, in their places
    expect(mulligan(["a", "b", "c", "d", "e", "f", "g"], 4, [1, 3])).toEqual(["a", "e", "c", "f", "g", "b", "d"]);
  });
  it("changes nothing when nothing is set aside", () => expect(mulligan(["a", "b", "c"], 2, [])).toEqual(["a", "b", "c"]));
});

describe("odds of a deck", () => {
  const line = (key: string, qty: number, card: Record<string, unknown>, zone = "main") =>
    ({ key, zone, qty, name: key, card: { type: "Unit", supertype: "", energy: 3, ...card } }) as never;
  const lines = [
    line("a", 3, { energy: 1 }),
    line("b", 3, { energy: 2, type: "Spell" }),
    line("c", 2, { energy: 5, supertype: "Champion" }),
    line("d", 1, { energy: 4, type: "Gear" }),
    line("e", 30, { energy: 6 }),
    line("champ", 1, { supertype: "Champion" }, "champion"),
    line("r", 12, { type: "Rune", energy: null }, "runes"),
  ];
  const o = odds(lines);
  it("tells the opening hand, the hand after replacing two cards, and three draws later", () => {
    expect(o.seen).toEqual([4, 6, 9]);
    expect(o.size).toBe(39);
  });
  it("gathers the cards by number of copies instead of repeating the same line", () => {
    expect(o.byCopies.map((g) => [g.copies, g.names])).toEqual([[30, ["e"]], [3, ["a", "b"]], [2, ["c"]], [1, ["d"]]]);
    expect(o.byCopies[1].chances[0]).toBeCloseTo(atLeastOne(39, 3, 4), 10);
    expect(o.byCopies[1].chances[1]).toBeCloseTo(atLeastOne(39, 3, 6), 10);
    expect(o.byCopies[1].chances[2]).toBeCloseTo(atLeastOne(39, 3, 9), 10);
  });
  it("tells the chance of having at least one card of a family", () => {
    const family = (id: string) => o.families.find((f) => f.id === "" + id)!;
    expect(family("cheap").copies).toBe(6); // energy 2 or less
    expect(family("cheap").chances[0]).toBeCloseTo(atLeastOne(39, 6, 4), 10);
    expect(family("Unit").copies).toBe(35);
    expect(family("Spell").copies).toBe(3);
    expect(family("Gear").copies).toBe(1);
    expect(family("champion").copies).toBe(2); // the chosen champion is not in the deck
  });
  it("leaves out the families the deck does not have", () => {
    expect(odds([line("a", 39, { energy: 5 })]).families.map((f) => f.id)).toEqual(["Unit"]);
  });
});
