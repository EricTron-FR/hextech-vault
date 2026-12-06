import { expect, test } from "vitest";
import type { Card } from "./api";
import { printing, regional } from "./pages/Wishlist";

const card = (key: string, number: string, variant: string) => ({ key, set: "UNL", number, variant, finishes: [] }) as unknown as Card;

test("a printing is told apart by its variant and by what its key adds", () => {
  expect(printing(card("unl-082", "082", "Standard"))).toBe("");
  expect(printing(card("unl-082a", "082a", "Alt Art"))).toBe("Alt Art");
  expect(printing(card("unl-082a-changsha-promo-top-32", "082a", "Promo (Chinese)"))).toBe("Promo (Chinese) · changsha top 32");
  expect(printing(card("unl-058-champion-summoner", "058", "Promo"))).toBe("Promo · champion summoner");
  expect(printing(card("unl-230*", "230*", "Overnumbered"))).toBe("Overnumbered");
});

test("only the promos of Chinese tournaments are regional", () => {
  expect(regional(card("unl-082a-changsha-promo-top-32", "082a", "Promo (Chinese)"))).toBe(true);
  expect(regional(card("unl-058-summoner", "058", "Promo"))).toBe(false);
  expect(regional(card("unl-082", "082", "Standard"))).toBe(false);
  expect(regional(card("x", "082", "Chinese"))).toBe(false);
  // One sold on Cardmarket (the foil runes of a bundle) is searched for like any other card.
  expect(regional({ ...card("ven-r05-promo", "R05", "Promo (Chinese)"), finishes: [{ linked: true }] } as unknown as Card)).toBe(false);
});
