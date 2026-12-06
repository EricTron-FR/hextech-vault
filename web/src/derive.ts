// Figures the screens derive from the catalogue. Everything here is pure.
import type { Card, Deck, Finish, FinishName, Lang } from "./api";
import { LANGS } from "./api";
import { code } from "./format";

export const ownedOf = (f: Finish): number => LANGS.reduce((n, l) => n + (f.own[l] ?? 0), 0);
export const owned = (c: Card): number => c.finishes.reduce((n, f) => n + ownedOf(f), 0);

/** Shown with a foil sheen: owned in foil, or printed in foil alone. */
export const shiny = (c: Card): boolean => {
  const foil = c.finishes.find((f) => f.finish === "foil");
  return foil !== undefined && (ownedOf(foil) > 0 || c.finishes.length === 1);
};

/** Value of the copies owned, each at its own finish's quote. No quote counts 0. */
export const cardValue = (c: Card): number => c.finishes.reduce((n, f) => n + ownedOf(f) * (f.price ?? 0), 0);

/** The finish the full set is counted in: non-foil for commons and uncommons, foil from rare up. */
export function refFinish(c: Card): Finish | undefined {
  return c.finishes.find((f) => f.finish === c.baseFinish) ?? c.finishes[0];
}

export const refPrice = (c: Card): number | null => refFinish(c)?.price ?? null;

/** Euros won or lost since the previous reading on the copies owned. */
export function dayDelta(c: Card): number {
  return c.finishes.reduce((n, f) => (f.price !== null && f.prev !== null ? n + ownedOf(f) * (f.price - f.prev) : n), 0);
}

/** Change of the reference quote since the previous reading, or null when one is missing. */
export function refDelta(c: Card): number | null {
  const f = refFinish(c);
  return f && f.price !== null && f.prev !== null ? f.price - f.prev : null;
}

export function byNumber(a: Card, b: Card): number {
  if (a.set !== b.set) return a.set < b.set ? -1 : 1;
  const an = a.n ?? 1e9;
  const bn = b.n ?? 1e9;
  return an - bn || a.number.localeCompare(b.number) || a.key.localeCompare(b.key);
}

/** The base cards not owned, one per line, ready to paste in a shopping list. */
export function missingText(cards: Card[]): string {
  return cards
    .filter((c) => c.base && owned(c) === 0)
    .sort(byNumber)
    .map((c) => `${code(c.set, c.number)} ${c.name}`)
    .join("\n");
}

export interface Trade {
  card: Card;
  finish: FinishName;
  lang: Lang;
  qty: number;
  price: number | null;
}

/** Copies beyond `keep` per card. The dearest copies are the ones kept. */
export function tradeList(cards: Card[], keep: number): Trade[] {
  const out: Trade[] = [];
  for (const c of cards) {
    if (owned(c) <= keep) continue;
    const piles = c.finishes
      .flatMap((f) => LANGS.map((lang) => ({ finish: f.finish, lang, qty: f.own[lang] ?? 0, price: f.price })))
      .filter((p) => p.qty > 0)
      .sort((a, b) => (b.price ?? 0) - (a.price ?? 0));
    let kept = keep;
    for (const p of piles) {
      const stay = Math.min(kept, p.qty);
      kept -= stay;
      if (p.qty > stay) out.push({ card: c, finish: p.finish, lang: p.lang, qty: p.qty - stay, price: p.price });
    }
  }
  return out;
}

export interface DeckLine {
  key: string;
  zone: string;
  name: string;
  card: Card | undefined;
  qty: number;
  owned: number;
  missing: number;
  /** Cost of the missing copies at the cheapest printing of that name. */
  cost: number;
  unit: number | null;
}

/** A deck needs a card by name: any printing owned counts, and what is left is priced at the cheapest one. */
export function deckLines(deck: Deck, cards: Card[]): DeckLine[] {
  const byKey = new Map(cards.map((c) => [c.key, c]));
  const byName = new Map<string, Card[]>();
  for (const c of cards) byName.set(c.name, [...(byName.get(c.name) ?? []), c]);
  return deck.cards.map((line) => {
    const card = byKey.get(line.key);
    const printings = card ? (byName.get(card.name) ?? [card]) : [];
    const have = printings.reduce((n, c) => n + owned(c), 0);
    const prices = printings.flatMap((c) => c.finishes.map((f) => f.low ?? f.price)).filter((p): p is number => p !== null);
    const unit = prices.length ? Math.min(...prices) : null;
    const missing = Math.max(0, line.qty - have);
    return { key: line.key, zone: line.zone, name: card?.name ?? line.key, card, qty: line.qty, owned: have, missing, cost: missing * (unit ?? 0), unit };
  });
}

/** Lower-case, accent-free text for searching. */
export function fold(s: string): string {
  // Typed apostrophes find the typographic ones of the catalogue ("Rek'Sai" = "Rek’Sai").
  return s.replace(/[’‘`]/g, "'").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();
}

export function matches(c: Card, query: string): boolean {
  const q = fold(query).trim();
  if (!q) return true;
  const hay = fold(`${c.name} ${c.key} ${c.set}-${c.number} ${c.set} ${c.number} ${c.type} ${c.rarity} ${c.domains.join(" ")}`);
  return q.split(/\s+/).every((w) => hay.includes(w));
}

/** Every printing of a card's name a deck can show, the plain one first, then by set and number. Tokens are left out. */
export function printingsOf(card: Card, cards: Card[]): Card[] {
  return cards
    .filter((c) => c.name === card.name && c.supertype !== "Token")
    .sort((a, b) => Number(b.base) - Number(a.base) || a.key.localeCompare(b.key));
}

/**
 * The deck with one printing shown in place of another: in one zone ("legend" for the legend),
 * or everywhere when none is given. Lines that become the same card are added up.
 */
export function withPrinting(deck: Deck, from: string, to: string, zone?: string): Deck {
  const cards: Deck["cards"] = [];
  for (const line of deck.cards) {
    const key = line.key === from && (!zone || zone === line.zone) ? to : line.key;
    const same = cards.find((c) => c.key === key && c.zone === line.zone);
    if (same) same.qty += line.qty;
    else cards.push({ ...line, key });
  }
  const legend = deck.legend === from && (!zone || zone === "legend") ? to : deck.legend;
  return { ...deck, legend, cards };
}
