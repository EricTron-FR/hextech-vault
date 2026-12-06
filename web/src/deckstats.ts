import type { DeckLine } from "./derive";

export interface DeckStats {
  /** Main-deck cards, the chosen champion included. Runes, battlefields and the reserve are left out. */
  cards: number;
  /** One step per energy cost from 0, the last one gathering 7 and more. */
  curve: { label: string; qty: number; parts: [string, number][] }[];
  /** Mean energy cost of the cards that have one; null when there is none. */
  average: number | null;
  /** Card types, most frequent first. */
  types: [string, number][];
  /** Domains of those cards, most present first: "Fury", "Fury+Chaos" for a card of both, "Colorless" for none. */
  domains: [string, number][];
}

const domainOf = (domains: string[]) => (domains.length ? domains.join("+") : "Colorless");

const LAST = 7;

export function deckStats(lines: DeckLine[]): DeckStats {
  const main = lines.filter((l) => (l.zone === "main" || l.zone === "champion") && l.card);
  const curve = Array.from({ length: LAST + 1 }, (_, i) => ({ label: i === LAST ? `${LAST}+` : String(i), qty: 0, parts: [] as [string, number][] }));
  const domains = new Map<string, number>();
  const steps = curve.map(() => new Map<string, number>());
  const types = new Map<string, number>();
  let costed = 0;
  let energy = 0;
  for (const l of main) {
    const c = l.card!;
    types.set(c.type || "Autre", (types.get(c.type || "Autre") ?? 0) + l.qty);
    const domain = domainOf(c.domains ?? []);
    domains.set(domain, (domains.get(domain) ?? 0) + l.qty);
    if (c.energy === null) continue;
    const step = Math.min(LAST, Math.max(0, c.energy));
    curve[step].qty += l.qty;
    steps[step].set(domain, (steps[step].get(domain) ?? 0) + l.qty);
    costed += l.qty;
    energy += l.qty * c.energy;
  }
  // Colorless last, then by weight: the same order in every step, so that the colours stack alike.
  const order = [...domains.entries()].sort((a, b) => Number(a[0] === "Colorless") - Number(b[0] === "Colorless") || b[1] - a[1] || a[0].localeCompare(b[0]));
  curve.forEach((step, i) => (step.parts = order.flatMap(([d]): [string, number][] => (steps[i].has(d) ? [[d, steps[i].get(d)!]] : []))));
  return {
    domains: order,
    cards: main.reduce((n, l) => n + l.qty, 0),
    curve,
    average: costed ? energy / costed : null,
    types: [...types.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])),
  };
}
