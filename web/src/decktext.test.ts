import { expect, test } from "vitest";
import type { Card, Deck } from "./api";
import { deckText, parseDeckText, resolveDeck } from "./decktext";

const card = (key: string, name: string, type: string, base = true) => ({ key, name, type, base, set: key.split("-")[0].toUpperCase(), number: key.split("-")[1] }) as Card;
const CARDS = [
  card("sfd-187", "Rek’Sai, Void Burrower", "Legend"),
  card("sfd-243", "Rek’Sai, Void Burrower", "Legend", false),
  card("sfd-029a", "Rek’Sai, Breacher", "Unit", false),
  card("sfd-029", "Rek’Sai, Breacher", "Unit"),
  card("ogn-001", "Falling Star", "Spell"),
  card("ogn-007", "Fury Rune", "Rune"),
  card("ogn-280", "Rockfall Path", "Battlefield"),
  card("ogn-050", "Salvage", "Spell"),
];
const TEXT = `Legend:
1 Rek'Sai, Void Burrower

Champion:
1 Rek'Sai, Breacher

MainDeck:
3 Falling Star
2x Unknown Card

Battlefields:
1 Rockfall Path

Runes:
6 Fury Rune

Sideboard:
2 Salvage
1 Falling Star
`;

test("a Piltover Archive list is read section by section", () => {
  const lines = parseDeckText(TEXT);
  expect(lines).toContainEqual({ section: "legend", qty: 1, name: "Rek'Sai, Void Burrower" });
  expect(lines).toContainEqual({ section: "champion", qty: 1, name: "Rek'Sai, Breacher" });
  expect(lines).toContainEqual({ section: "main", qty: 2, name: "Unknown Card" });
  expect(lines).toContainEqual({ section: "side", qty: 1, name: "Falling Star" });
  expect(lines).toHaveLength(8);
});

test("names find the standard printing whatever the apostrophe, and what is unknown is reported", () => {
  const r = resolveDeck(parseDeckText(TEXT), CARDS);
  expect(r.legend).toBe("sfd-187");
  expect(r.cards).toEqual([
    { key: "sfd-029", zone: "champion", qty: 1 },
    { key: "ogn-001", zone: "main", qty: 3 },
    { key: "ogn-280", zone: "battlefield", qty: 1 },
    { key: "ogn-007", zone: "runes", qty: 6 },
    { key: "ogn-050", zone: "side", qty: 2 },
    { key: "ogn-001", zone: "side", qty: 1 },
  ]);
  expect(r.unknown).toEqual(["Unknown Card"]);
});

test("a list without headings goes to the main deck, each card to the zone of its type", () => {
  const r = resolveDeck(parseDeckText("3 Falling Star\n6 Fury Rune\n1 Rockfall Path\n1 Rek’Sai, Void Burrower\nFalling Star"), CARDS);
  expect(r.legend).toBe("sfd-187");
  expect(r.cards).toEqual([
    { key: "ogn-001", zone: "main", qty: 4 },
    { key: "ogn-007", zone: "runes", qty: 6 },
    { key: "ogn-280", zone: "battlefield", qty: 1 },
  ]);
});

test("a deck is written back in the same format", () => {
  const r = resolveDeck(parseDeckText(TEXT), CARDS);
  const deck: Deck = { id: 1, name: "x", legend: r.legend, cards: r.cards };
  const again = resolveDeck(parseDeckText(deckText(deck, CARDS)), CARDS);
  expect(again.legend).toBe(r.legend);
  expect(again.cards).toEqual(r.cards);
  expect(deckText(deck, CARDS)).toContain("MainDeck:\n3 Falling Star");
});
