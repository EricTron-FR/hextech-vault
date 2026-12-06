// What a card says in another language, to show it to an opponent who does not read yours.
import type { Card } from "./api";
import { matches } from "./derive";

export type TextLang = "EN" | "TC" | "SC";
export interface CardText {
  name: string;
  rules?: string;
  effect?: string;
}
/** Card name (English) → language → what is printed. */
export type Texts = Record<string, Partial<Record<TextLang, CardText>>>;

export const TEXT_LANGS: [TextLang, string][] = [["TC", "繁體中文"], ["SC", "简体中文"], ["EN", "English"]];

export interface Piece {
  kind: "text" | "keyword" | "energy" | "rune" | "might" | "exhaust" | "arrow" | "break";
  value: string;
  /** Inside a reminder, printed in italics on the card. */
  note?: true;
}

const TOKEN = /(:rb_[a-z0-9_]+:|\[[^\]\n]*\]|\n)/;

/** A rules text as the source writes it ("[Accelerate] _(pay :rb_energy_1:)_"), cut into what to draw. */
export function pieces(rules: string): Piece[] {
  const out: Piece[] = [];
  // Reminders sit between underscores; they never nest.
  rules.split(/_(\([\s\S]*?\))_/).forEach((part, i) => {
    const note = i % 2 === 1;
    for (const bit of part.split(TOKEN)) {
      if (!bit) continue;
      let p: Piece;
      const symbol = /^:rb_([a-z0-9_]+):$/.exec(bit);
      if (bit === "\n") p = { kind: "break", value: "" };
      else if (bit === "[>]") p = { kind: "arrow", value: "" };
      else if (bit.startsWith("[") && bit.endsWith("]")) p = { kind: "keyword", value: bit.slice(1, -1) };
      else if (!symbol) p = { kind: "text", value: bit };
      else if (symbol[1].startsWith("energy_")) p = { kind: "energy", value: symbol[1].slice(7) };
      else if (symbol[1].startsWith("rune_")) p = { kind: "rune", value: symbol[1].slice(5) };
      else if (symbol[1] === "might") p = { kind: "might", value: "" };
      else if (symbol[1] === "exhaust") p = { kind: "exhaust", value: "" };
      else p = { kind: "text", value: symbol[1].replace(/_/g, " ") };
      if (note) p.note = true;
      out.push(p);
    }
  });
  return out;
}

/** The text of a card in a language. Traditional Chinese falls back on simplified: not every set is out in Taiwan. */
export function textIn(texts: Texts, name: string, lang: TextLang): { lang: TextLang; text: CardText } | null {
  const of = texts[name];
  if (!of) return null;
  for (const l of lang === "TC" ? (["TC", "SC"] as const) : [lang]) {
    const text = of[l];
    if (text) return { lang: l, text };
  }
  return null;
}

/** Cards answering a search by name, number or the name printed in Chinese: one line per card, its plain printing first. */
export function findCards(cards: Card[], texts: Texts, query: string, limit = 12): Card[] {
  const q = query.trim();
  if (!q) return [];
  const printed = (c: Card) => Object.values(texts[c.name] ?? {}).some((t) => t && t.name.replace(/\s/g, "").includes(q.replace(/\s/g, "")));
  const best = new Map<string, Card>();
  for (const c of cards) {
    if (!matches(c, q) && !printed(c)) continue;
    const kept = best.get(c.name);
    if (!kept || (c.base && !kept.base)) best.set(c.name, c);
    if (best.size >= limit && !kept) break;
  }
  return [...best.values()].slice(0, limit);
}
