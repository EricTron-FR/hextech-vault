// Drawing from a deck: a shuffle, an opening hand, and the odds of seeing a card. All pure.
import type { DeckLine } from "./derive";

/** Cards of the opening hand, and how many of them may be set aside for others. */
export const HAND = 4;
export const MULLIGAN = 2;

/** The main deck card by card, as it is shuffled. The chosen champion starts outside of it. */
export const mainDeck = (lines: DeckLine[]): string[] => lines.filter((l) => l.zone === "main").flatMap((l) => Array<string>(l.qty).fill(l.key));

/** A shuffled copy (Fisher-Yates). The dice are passed in so that a test can load them. */
export function shuffled<T>(list: T[], random: () => number = Math.random): T[] {
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

/** The deck after a mulligan: the cards set aside go under the deck, the next ones take their places in hand. */
export function mulligan<T>(deck: T[], hand: number, aside: number[]): T[] {
  if (aside.length === 0) return deck;
  const out = [...deck];
  const gone = aside.map((i) => deck[i]);
  const fresh = out.splice(hand, aside.length);
  aside.forEach((i, n) => (out[i] = fresh[n]));
  return [...out, ...gone];
}

/** Chance of at least one of `copies` among the first `drawn` cards of a deck of `size` (hypergeometric). */
export function atLeastOne(size: number, copies: number, drawn: number): number {
  if (copies <= 0 || size <= 0) return 0;
  if (drawn > size - copies) return 1;
  let none = 1;
  for (let i = 0; i < drawn; i++) none *= (size - copies - i) / (size - i);
  return 1 - none;
}

/** A group of cards and the chance of holding at least one of them, at each moment of `Odds.seen`. */
export interface OddsRow {
  id: string;
  copies: number;
  names: string[];
  chances: number[];
}

export interface Odds {
  /** Cards of the main deck: the chosen champion starts outside of it. */
  size: number;
  /** Cards seen at each moment: the opening hand, the hand after replacing two cards, three draws later. */
  seen: number[];
  /** Families worth opening on: "cheap" (2 energy or less), a type ("Unit", "Spell", "Gear"), "champion". Those the deck has. */
  families: OddsRow[];
  /** One row per number of copies (id "3"), the most copies first: every card played in that many copies has the same chance. */
  byCopies: OddsRow[];
}

/** The chances of a deck list, card by card and family by family. */
export function odds(lines: DeckLine[]): Odds {
  const main = lines.filter((l) => l.zone === "main");
  const size = main.reduce((n, l) => n + l.qty, 0);
  const seen = [HAND, HAND + MULLIGAN, HAND + MULLIGAN + 3];
  const row = (id: string, list: DeckLine[], copies: number): OddsRow => ({
    id,
    copies,
    names: [...new Set(list.map((l) => l.name))].sort((a, b) => a.localeCompare(b)),
    chances: seen.map((n) => atLeastOne(size, copies, n)),
  });
  const family = (id: string, keep: (l: DeckLine) => boolean) => {
    const list = main.filter(keep);
    return row(id, list, list.reduce((n, l) => n + l.qty, 0));
  };
  const families = [
    family("cheap", (l) => l.card?.energy != null && l.card.energy <= 2),
    family("Unit", (l) => l.card?.type === "Unit"),
    family("Spell", (l) => l.card?.type === "Spell"),
    family("Gear", (l) => l.card?.type === "Gear"),
    family("champion", (l) => l.card?.supertype === "Champion"),
  ].filter((f) => f.copies > 0);
  const counts = [...new Set(main.map((l) => l.qty))].sort((a, b) => b - a);
  return { size, seen, families, byCopies: counts.map((k) => row(String(k), main.filter((l) => l.qty === k), k)) };
}
