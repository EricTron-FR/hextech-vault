// Choices made over the catalogue: what to buy, what to show first, what a trade is worth. All pure.
import type { Card, FinishName } from "./api";
import { cardValue, owned, ownedOf, refFinish, refPrice, byNumber } from "./derive";
import { parseDeckText, resolveDeck } from "./decktext";

/** What a missing card costs to buy: the low price of its reference finish, else its quote. */
export const buyPrice = (c: Card): number | null => refFinish(c)?.low ?? refFinish(c)?.price ?? null;

/** The missing base cards a budget buys, cheapest first: the way to close the most slots with the money. */
export function budgetPick(cards: Card[], cents: number): { picked: Card[]; spent: number; left: number } {
  const missing = cards.filter((c) => c.base && owned(c) === 0 && buyPrice(c) !== null).sort((a, b) => buyPrice(a)! - buyPrice(b)! || byNumber(a, b));
  const picked: Card[] = [];
  let spent = 0;
  for (const c of missing) {
    if (spent + buyPrice(c)! > cents) break;
    picked.push(c);
    spent += buyPrice(c)!;
  }
  return { picked, spent, left: missing.length - picked.length };
}

export type SortMode = "number" | "priceUp" | "priceDown" | "value";

/** A sorted copy. Cards without a price close the list whichever way prices are sorted. */
export function sortCards(cards: Card[], mode: SortMode): Card[] {
  const list = [...cards];
  if (mode === "number") return list.sort(byNumber);
  if (mode === "value") return list.sort((a, b) => cardValue(b) - cardValue(a) || byNumber(a, b));
  const dir = mode === "priceUp" ? 1 : -1;
  return list.sort((a, b) => {
    const pa = refPrice(a);
    const pb = refPrice(b);
    if (pa === null || pb === null) return pa === pb ? byNumber(a, b) : pa === null ? 1 : -1;
    return dir * (pa - pb) || byNumber(a, b);
  });
}

export interface Top {
  card: Card;
  finish: FinishName;
  qty: number;
  price: number;
}

/** The dearest finishes in the collection, by the price of one copy. */
export function topOwned(cards: Card[], n: number): Top[] {
  return cards
    .flatMap((c) => c.finishes.map((f) => ({ card: c, finish: f.finish, qty: ownedOf(f), price: f.price ?? 0 })))
    .filter((t) => t.qty > 0 && t.price > 0)
    .sort((a, b) => b.price - a.price || byNumber(a.card, b.card))
    .slice(0, n);
}

export interface TradeLine {
  key: string;
  finish: FinishName;
  qty: number;
}

export const linePrice = (l: TradeLine, byKey: Map<string, Card>): number | null => byKey.get(l.key)?.finishes.find((f) => f.finish === l.finish)?.price ?? null;

/** Both sides of a trade at today's quotes. diff > 0: the owner receives more than they give. */
export function tradeBalance(give: TradeLine[], get: TradeLine[], byKey: Map<string, Card>) {
  let unpriced = 0;
  const sum = (lines: TradeLine[]) =>
    lines.reduce((n, l) => {
      const p = linePrice(l, byKey);
      if (p === null) unpriced += 1;
      return n + l.qty * (p ?? 0);
    }, 0);
  const g = sum(give);
  const r = sum(get);
  return { give: g, get: r, diff: r - g, unpriced };
}

/** A pasted list ("2 Falling Star", a deck export…) as wishes: one line per card, quantities added up. */
export function wishText(text: string, cards: Card[]): { wishes: { key: string; qty: number }[]; unknown: string[] } {
  const read = resolveDeck(parseDeckText(text), cards);
  const wishes: { key: string; qty: number }[] = [];
  const add = (key: string, qty: number) => {
    const had = wishes.find((w) => w.key === key);
    if (had) had.qty += qty;
    else wishes.push({ key, qty });
  };
  if (read.legend) add(read.legend, 1);
  for (const c of read.cards) add(c.key, c.qty);
  return { wishes, unknown: read.unknown };
}

export type Split = "set" | "rarity" | "domain" | "finish";
export interface Share {
  label: string;
  cents: number;
  copies: number;
}

/** Where the value of the collection sits. A card of two domains counts half in each, so that the parts add up. */
export function breakdown(cards: Card[], by: Split): Share[] {
  const parts = new Map<string, Share>();
  const add = (label: string, cents: number, copies: number) => {
    const p = parts.get(label) ?? { label, cents: 0, copies: 0 };
    p.cents += cents;
    p.copies += copies;
    parts.set(label, p);
  };
  for (const c of cards) {
    for (const f of c.finishes) {
      const n = ownedOf(f);
      if (n === 0) continue;
      const cents = n * (f.price ?? 0);
      if (by === "finish") add(f.finish === "foil" ? "Foil" : "Non-foil", cents, n);
      else if (by === "set") add(c.set, cents, n);
      else if (by === "rarity") add(c.rarity || "Sans rareté", cents, n);
      else {
        const domains = c.domains.length ? c.domains : ["Sans domaine"];
        for (const d of domains) add(d, cents / domains.length, n / domains.length);
      }
    }
  }
  return [...parts.values()].sort((a, b) => b.cents - a.cents || a.label.localeCompare(b.label));
}

/**
 * A list to paste into a Cardmarket wants list: "quantity name", one line per card name. Cardmarket
 * asks which printing afterwards, so two printings of one name are one line.
 */
export function cardmarketText(lines: { qty: number; name: string }[]): string {
  const byName = new Map<string, number>();
  for (const l of lines) {
    const name = l.name.replace(/[\u2018\u2019]/g, "'"); // Cardmarket writes straight apostrophes
    if (l.qty > 0) byName.set(name, (byName.get(name) ?? 0) + l.qty);
  }
  return [...byName].map(([name, qty]) => `${qty} ${name}`).join("\n");
}
