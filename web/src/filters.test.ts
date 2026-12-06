import { expect, it } from "vitest";
import type { Card } from "./api";
import { NO_FILTER, filtering, passes } from "./filters";

const card = (variant: string) => ({ set: "OGN", domains: [], type: "Unit", rarity: "Epic", variant }) as unknown as Card;

it("narrows to one version of the cards, overnumbered for instance", () => {
  const f = { ...NO_FILTER, variant: "Overnumbered" };
  expect(filtering(f)).toBe(true);
  expect(passes(card("Overnumbered"), f)).toBe(true);
  expect(passes(card("Alt Art"), f)).toBe(false);
  expect(passes(card(""), { ...NO_FILTER, variant: "Standard" })).toBe(true);
});
