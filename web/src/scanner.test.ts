import { describe, expect, it } from "vitest";
import type { Card } from "./api";
import { stage, verdict } from "./pages/Scanner";

const card = (key: string, name: string, variant = "Standard") => ({ key, name, variant }) as Card;
const g = (key: string, name: string, score: number, variant?: string) => ({ card: card(key, name, variant), score });

describe("verdict", () => {
  it("is sure of a card that stands out", () => {
    expect(verdict([g("a", "Leona", 0.8), g("b", "Garen", 0.3)]).sure?.key).toBe("a");
  });
  it("takes the plain printing when a promo or a metal card shares its art", () => {
    const v = verdict([g("a-promo", "Leona", 0.8, "Promo"), g("a", "Leona", 0.78), g("a-metal", "Leona", 0.77, "Metal"), g("b", "Garen", 0.3)]);
    expect(v.sure?.key).toBe("a");
  });
  it("asks which printing when two plain ones share their art, and only those", () => {
    const v = verdict([g("a", "Fury Rune", 0.8), g("a2", "Fury Rune", 0.78), g("a-promo", "Fury Rune", 0.78, "Promo"), g("b", "Garen", 0.3)]);
    expect(v.sure).toBeNull();
    expect(v.choices.map((c) => c.card.key)).toEqual(["a", "a2"]);
  });
  it("asks which printing when none of the twins is plain", () => {
    const v = verdict([g("a-promo", "Leona", 0.8, "Promo"), g("a-metal", "Leona", 0.78, "Metal"), g("b", "Garen", 0.3)]);
    expect(v.sure).toBeNull();
    expect(v.choices.map((c) => c.card.key)).toEqual(["a-promo", "a-metal"]);
  });
  it("shows every guess when no card stands out", () => {
    const v = verdict([g("a", "Leona", 0.4), g("b", "Garen", 0.36)]);
    expect(v.sure).toBeNull();
    expect(v.choices).toHaveLength(2);
  });
  it("says nothing of an empty frame", () => {
    expect(verdict([g("a", "Leona", 0.2), g("b", "Garen", 0.19)])).toEqual({ sure: null, choices: [] });
    expect(verdict([])).toEqual({ sure: null, choices: [] });
  });
});

describe("stage", () => {
  it("puts a new card on top and counts a card seen again", () => {
    let lines = stage([], "a", "foil", "EN");
    lines = stage(lines, "b", "normal", "EN");
    lines = stage(lines, "a", "foil", "EN");
    expect(lines.map((l) => [l.key, l.qty])).toEqual([["a", 2], ["b", 1]]);
  });
  it("keeps languages and finishes apart", () => {
    const lines = stage(stage(stage([], "a", "foil", "EN"), "a", "foil", "ZH"), "a", "normal", "EN");
    expect(lines).toHaveLength(3);
  });
});
