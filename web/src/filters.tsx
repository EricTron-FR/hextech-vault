import { useMemo } from "react";
import type { Card } from "./api";

/** The five ways of narrowing a list of cards. "" = no limit on that side. */
export interface Filters {
  set: string;
  domain: string;
  type: string;
  rarity: string;
  variant: string; // Standard, Alt Art, Overnumbered, Promo…
}
export const NO_FILTER: Filters = { set: "", domain: "", type: "", rarity: "", variant: "" };

export const passes = (c: Card, f: Filters) =>
  (!f.set || c.set === f.set) && (!f.domain || c.domains.includes(f.domain)) && (!f.type || c.type === f.type) && (!f.rarity || c.rarity === f.rarity) && (!f.variant || (c.variant || "Standard") === f.variant);
export const filtering = (f: Filters) => Boolean(f.set || f.domain || f.type || f.rarity || f.variant);

const uniq = (list: string[]) => [...new Set(list.filter(Boolean))].sort();
const LABELS: [keyof Filters, string][] = [["set", "Set"], ["domain", "Domaine"], ["type", "Type"], ["rarity", "Rareté"], ["variant", "Version"]];

/** One select per side, filled with what the given cards really contain. */
export function FilterBar({ cards, value, onChange, hide = [] }: { cards: Card[]; value: Filters; onChange: (f: Filters) => void; hide?: (keyof Filters)[] }) {
  const options = useMemo(
    () => ({ set: uniq(cards.map((c) => c.set)), domain: uniq(cards.flatMap((c) => c.domains)), type: uniq(cards.map((c) => c.type)), rarity: uniq(cards.map((c) => c.rarity)), variant: uniq(cards.map((c) => c.variant || "Standard")) }),
    [cards],
  );
  return (
    <>
      {LABELS.filter(([k]) => !hide.includes(k)).map(([k, label]) => (
        <select key={k} className={`input ${value[k] ? "on" : ""}`} value={value[k]} onChange={(e) => onChange({ ...value, [k]: e.target.value })} aria-label={label}>
          <option value="">{label}</option>
          {options[k].map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>
      ))}
    </>
  );
}
