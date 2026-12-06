import type { Card, Deck, DeckCard, Zone } from "./api";
import { fold } from "./derive";

/** Where a line of a pasted list goes. "auto" = no heading above it: the type of the card decides. */
type Section = Zone | "legend" | "auto";

export interface TextLine {
  section: Section;
  qty: number;
  name: string;
}

/** The headings of a Piltover Archive export, and a few spellings found elsewhere. */
const HEADINGS: Record<string, Section> = {
  legend: "legend",
  legende: "legend",
  champion: "champion",
  maindeck: "main",
  main: "main",
  deck: "main",
  battlefields: "battlefield",
  battlefield: "battlefield",
  runes: "runes",
  rune: "runes",
  sideboard: "side",
  side: "side",
  reserve: "side",
};

const TITLES: [Section, string][] = [
  ["legend", "Legend"],
  ["champion", "Champion"],
  ["main", "MainDeck"],
  ["battlefield", "Battlefields"],
  ["runes", "Runes"],
  ["side", "Sideboard"],
];

/** Reads "3 Falling Star" lines under "MainDeck:" headings. Empty lines and unknown headings change nothing. */
export function parseDeckText(text: string): TextLine[] {
  const out: TextLine[] = [];
  let section: Section = "auto";
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line) continue;
    const heading = HEADINGS[fold(line).replace(/[\s:]/g, "")];
    if (heading && (line.endsWith(":") || !/\d/.test(line))) {
      // "Runes:" is a heading; so is a bare "Sideboard". A card is never named like one.
      section = heading;
      continue;
    }
    const m = /^(\d+)\s*x?\s+(.+)$/i.exec(line);
    out.push({ section, qty: m ? Number(m[1]) : 1, name: (m ? m[2] : line).trim() });
  }
  return out.filter((l) => l.qty > 0);
}

const nameKey = (s: string) => fold(s).replace(/\s+/g, " ").trim();

function zoneOf(c: Card): Zone {
  if (c.type === "Rune") return "runes";
  if (c.type === "Battlefield") return "battlefield";
  return "main";
}

/** Turns names into cards: the standard printing of each name. Names found nowhere are listed apart. */
export function resolveDeck(lines: TextLine[], cards: Card[]): { legend: string; cards: DeckCard[]; unknown: string[] } {
  const byName = new Map<string, Card>();
  for (const c of cards) {
    const k = nameKey(c.name);
    const had = byName.get(k);
    if (!had || (c.base && !had.base)) byName.set(k, c);
  }
  let legend = "";
  const out: DeckCard[] = [];
  const unknown: string[] = [];
  for (const l of lines) {
    const c = byName.get(nameKey(l.name));
    if (!c) {
      if (!unknown.includes(l.name)) unknown.push(l.name);
      continue;
    }
    if (l.section === "legend" || (l.section === "auto" && c.type === "Legend")) {
      legend ||= c.key;
      continue;
    }
    const zone = l.section === "auto" ? zoneOf(c) : l.section;
    const found = out.find((x) => x.key === c.key && x.zone === zone);
    if (found) found.qty += l.qty;
    else out.push({ key: c.key, zone, qty: l.qty });
  }
  return { legend, cards: out, unknown };
}

/** Writes a deck the way Piltover Archive does, so that it can be pasted there or anywhere else. */
export function deckText(deck: Deck, cards: Card[]): string {
  const byKey = new Map(cards.map((c) => [c.key, c]));
  const blocks: string[] = [];
  for (const [section, title] of TITLES) {
    const rows =
      section === "legend"
        ? deck.legend && byKey.get(deck.legend)
          ? [`1 ${byKey.get(deck.legend)!.name}`]
          : []
        : deck.cards.filter((c) => c.zone === section && byKey.get(c.key)).map((c) => `${c.qty} ${byKey.get(c.key)!.name}`);
    if (rows.length) blocks.push(`${title}:\n${rows.join("\n")}`);
  }
  return blocks.join("\n\n") + "\n";
}
