import { expect, test } from "vitest";
import type { Card } from "./api";
import type { DeckLine } from "./derive";
import { deckStats } from "./deckstats";

const line = (zone: string, qty: number, card: Partial<Card>) => ({ zone, qty, card: { domains: [], type: "Unit", energy: null, ...card } }) as unknown as DeckLine;

test("the curve counts the main deck by energy, with every step from 0 and a last one for 7 and more", () => {
  const s = deckStats([
    line("main", 3, { energy: 2 }),
    line("main", 2, { energy: 2, type: "Spell" }),
    line("main", 1, { energy: 9 }),
    line("main", 1, { energy: 7 }),
    line("side", 3, { energy: 1 }),
    line("runes", 12, { type: "Rune" }),
  ]);
  expect(s.curve.map((b) => b.qty)).toEqual([0, 0, 5, 0, 0, 0, 0, 2]);
  expect(s.curve.map((b) => b.label)).toEqual(["0", "1", "2", "3", "4", "5", "6", "7+"]);
  expect(s.types).toEqual([["Unit", 5], ["Spell", 2]]);
  expect(s.cards).toBe(7);
  expect(s.average).toBeCloseTo((3 * 2 + 2 * 2 + 9 + 7) / 7);
});

test("a deck without main cards has an empty curve and no average", () => {
  const s = deckStats([line("runes", 12, { type: "Rune" })]);
  expect(s.cards).toBe(0);
  expect(s.average).toBeNull();
  expect(s.types).toEqual([]);
});

test("each step of the curve and the whole deck are split by domain, the most present first", () => {
  const s = deckStats([
    line("main", 3, { energy: 2, domains: ["Fury"] }),
    line("main", 2, { energy: 2, domains: ["Chaos"] }),
    line("main", 4, { energy: 3, domains: ["Chaos"] }),
    line("champion", 1, { energy: 3, domains: ["Fury", "Chaos"] }),
    line("main", 1, { energy: 1, domains: [] }),
  ]);
  expect(s.domains).toEqual([["Chaos", 6], ["Fury", 3], ["Fury+Chaos", 1], ["Colorless", 1]]);
  expect(s.curve[2].parts).toEqual([["Chaos", 2], ["Fury", 3]]);
  expect(s.curve[3].parts).toEqual([["Chaos", 4], ["Fury+Chaos", 1]]);
  expect(s.curve[0].parts).toEqual([]);
});
