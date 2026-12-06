// What can be said of a deck beyond its list: whether a tournament would take it, which of its
// cards other decks ask for too, what changed between two versions, how its matches went.
import type { Card, Deck, DeckCard, Game } from "./api";
import { owned } from "./derive";

export type Bans = Record<string, { since: string; reason: string }>;

export interface Issue {
  code: "legend" | "champion" | "champion-legend" | "main" | "runes" | "battlefields" | "battlefield-twice" | "side" | "copies" | "domains" | "rune-domains" | "banned";
  /** What is wrong, in French; the names it is about come apart. */
  text: string;
  names?: string[];
}

export const MAIN = 40;
export const RUNES = 12;
export const BATTLEFIELDS = 3;
export const SIDE = 10;
const COPIES = 3;

/** "Rek’Sai, Breacher" → "Rek’Sai": the champion a card or a legend belongs to. */
const championOf = (name: string) => name.split(",")[0].trim();

/**
 * What stands between a deck and a constructed tournament (rules of 2026: 40 cards with the chosen
 * champion, 12 runes, 3 battlefields, 10 cards in reserve at most, 3 copies of a name, everything
 * within the legend's domains, nothing banned). Signature cards of another champion are not checked.
 */
export function legality(deck: Deck, cards: Card[], bans: Bans): Issue[] {
  const byKey = new Map(cards.map((c) => [c.key, c]));
  const lines = deck.cards.flatMap((l) => (byKey.get(l.key) ? [{ ...l, card: byKey.get(l.key)! }] : []));
  const count = (zone: DeckCard["zone"]) => lines.filter((l) => l.zone === zone).reduce((n, l) => n + l.qty, 0);
  const uniq = (names: string[]) => [...new Set(names)].sort((a, b) => a.localeCompare(b));
  const out: Issue[] = [];
  const legend = byKey.get(deck.legend);
  if (!legend) out.push({ code: "legend", text: "Pas de légende." });

  const champion = lines.find((l) => l.zone === "champion");
  if (!champion) out.push({ code: "champion", text: "Pas de champion choisi." });
  else if (legend && championOf(champion.card.name) !== championOf(legend.name)) out.push({ code: "champion-legend", text: "Le champion choisi n'est pas celui de la légende.", names: [champion.card.name] });

  const main = count("main") + count("champion");
  if (main !== MAIN) out.push({ code: "main", text: `Deck principal : ${main} cartes avec le champion choisi, il en faut ${MAIN}.` });
  const runes = count("runes");
  if (runes !== RUNES) out.push({ code: "runes", text: `Runes : ${runes}, il en faut ${RUNES}.` });
  const fields = lines.filter((l) => l.zone === "battlefield");
  if (count("battlefield") !== BATTLEFIELDS) out.push({ code: "battlefields", text: `Champs de bataille : ${count("battlefield")}, il en faut ${BATTLEFIELDS}.` });
  const twice = uniq(fields.filter((l) => l.qty > 1 || fields.some((o) => o !== l && o.card.name === l.card.name)).map((l) => l.card.name));
  if (twice.length) out.push({ code: "battlefield-twice", text: "Un champ de bataille en double.", names: twice });
  const side = count("side");
  if (side > SIDE) out.push({ code: "side", text: `Réserve : ${side} cartes, ${SIDE} au plus.` });

  const copies = new Map<string, number>();
  for (const l of lines) if (l.zone === "main" || l.zone === "champion" || l.zone === "side") copies.set(l.card.name, (copies.get(l.card.name) ?? 0) + l.qty);
  const over = uniq([...copies].filter(([, n]) => n > COPIES).map(([name]) => name));
  if (over.length) out.push({ code: "copies", text: `Plus de ${COPIES} exemplaires, réserve comprise.`, names: over });

  if (legend) {
    const outside = (l: (typeof lines)[number]) => l.card.domains.some((d) => d !== "Colorless" && !legend.domains.includes(d));
    const cardsOut = uniq(lines.filter((l) => l.zone !== "runes" && l.zone !== "battlefield" && outside(l)).map((l) => l.card.name));
    if (cardsOut.length) out.push({ code: "domains", text: "Hors des domaines de la légende.", names: cardsOut });
    const runesOut = uniq(lines.filter((l) => l.zone === "runes" && outside(l)).map((l) => l.card.name));
    if (runesOut.length) out.push({ code: "rune-domains", text: "Runes hors des domaines de la légende.", names: runesOut });
  }

  const banned = uniq([...(legend ? [legend.name] : []), ...lines.map((l) => l.card.name)].filter((name) => bans[name]));
  if (banned.length) out.push({ code: "banned", text: "Cartes bannies en tournoi.", names: banned });
  return out;
}

export interface Shared {
  name: string;
  key: string;
  owned: number;
  needed: number;
  short: number;
  decks: { id: number; name: string; qty: number }[];
}

/** Cards two decks or more ask for, when the copies owned cannot build them all at once. Runes are left out: they are never short. */
export function sharedCards(decks: Deck[], cards: Card[]): Shared[] {
  const byKey = new Map(cards.map((c) => [c.key, c]));
  const have = new Map<string, number>();
  for (const c of cards) have.set(c.name, (have.get(c.name) ?? 0) + owned(c));
  const asked = new Map<string, Shared>();
  for (const d of decks) {
    const need = new Map<string, { qty: number; key: string }>();
    for (const key of d.legend ? [d.legend] : []) if (byKey.get(key)) need.set(byKey.get(key)!.name, { qty: 1, key });
    for (const l of d.cards) {
      const c = byKey.get(l.key);
      if (!c || l.zone === "runes") continue;
      need.set(c.name, { qty: (need.get(c.name)?.qty ?? 0) + l.qty, key: need.get(c.name)?.key ?? l.key });
    }
    for (const [name, { qty, key }] of need) {
      const s = asked.get(name) ?? { name, key, owned: have.get(name) ?? 0, needed: 0, short: 0, decks: [] };
      s.needed += qty;
      s.decks.push({ id: d.id, name: d.name, qty });
      asked.set(name, s);
    }
  }
  return [...asked.values()]
    .filter((s) => s.decks.length > 1 && s.needed > s.owned)
    .map((s) => ({ ...s, short: s.needed - s.owned }))
    .sort((a, b) => b.short - a.short || a.name.localeCompare(b.name));
}

export interface Change {
  name: string;
  part: "main" | "side" | "runes" | "battlefield";
  delta: number;
}
const PARTS: Change["part"][] = ["main", "side", "runes", "battlefield"];

/** From one list to another: what came in (first) and what went out, by name. The chosen champion counts with the main deck. */
export function diffLists(before: DeckCard[], after: DeckCard[], cards: Card[]): Change[] {
  const byKey = new Map(cards.map((c) => [c.key, c]));
  const tally = (list: DeckCard[]) => {
    const m = new Map<string, number>();
    for (const l of list) {
      const id = `${l.zone === "champion" ? "main" : l.zone}\n${byKey.get(l.key)?.name ?? l.key}`;
      m.set(id, (m.get(id) ?? 0) + l.qty);
    }
    return m;
  };
  const a = tally(before);
  const b = tally(after);
  const out: Change[] = [];
  for (const id of new Set([...a.keys(), ...b.keys()])) {
    const delta = (b.get(id) ?? 0) - (a.get(id) ?? 0);
    const [part, name] = id.split("\n");
    if (delta) out.push({ name, part: part as Change["part"], delta });
  }
  return out.sort((x, y) => PARTS.indexOf(x.part) - PARTS.indexOf(y.part) || Math.sign(y.delta) - Math.sign(x.delta) || x.name.localeCompare(y.name));
}

export interface Tally {
  played: number;
  won: number;
  lost: number;
  drawn: number;
  /** Share of the decided matches that were won; null when none was decided. */
  rate: number | null;
}

function tallyOf(games: Game[]): Tally {
  const won = games.filter((g) => g.wins > g.losses).length;
  const lost = games.filter((g) => g.wins < g.losses).length;
  return { played: games.length, won, lost, drawn: games.length - won - lost, rate: won + lost ? won / (won + lost) : null };
}

/** How a set of matches went: overall, against each opponent (most played first), and by who started. */
export function record(games: Game[]) {
  const groups = new Map<string, Game[]>();
  for (const g of games) groups.set(g.opponent, [...(groups.get(g.opponent) ?? []), g]);
  return {
    total: tallyOf(games),
    byOpponent: [...groups].map(([opponent, list]) => ({ opponent, ...tallyOf(list) })).sort((a, b) => b.played - a.played || a.opponent.localeCompare(b.opponent)),
    first: { me: tallyOf(games.filter((g) => g.first === "me")), them: tallyOf(games.filter((g) => g.first === "them")) },
  };
}
