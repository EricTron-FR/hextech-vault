import { useMemo } from "react";
import type { Card } from "./api";
import { byNumber, owned } from "./derive";
import { code } from "./format";
import { useShell } from "./ui";

/**
 * The set as one strip: a mark per collector number, lit when the card is owned.
 * The holes of a set show at a glance, the way a binder shows its empty pockets.
 */
export function SetStrip({ cards, height = 10 }: { cards: Card[]; height?: number }) {
  const base = useMemo(() => cards.filter((c) => c.base).sort(byNumber), [cards]);
  if (base.length === 0) return null;
  const have = base.filter((c) => owned(c) > 0).length;
  return (
    <svg className="strip" viewBox={`0 0 ${base.length} 1`} preserveAspectRatio="none" height={height} role="img" aria-label={`${have} cartes de base possédées sur ${base.length}`}>
      <rect x="0" y="0" width={base.length} height="1" className="strip-bg" />
      {base.map((c, i) => (owned(c) > 0 ? <rect key={c.key} x={i} y="0" width="1.02" height="1" className="strip-on" /> : null))}
    </svg>
  );
}

/** The same strip, large: one cell per number, grouped by tens, each one opening its card. */
export function SetMap({ cards }: { cards: Card[] }) {
  const { select, selected } = useShell();
  const base = useMemo(() => cards.filter((c) => c.base).sort(byNumber), [cards]);
  if (base.length === 0) return null;
  const tens: Card[][] = [];
  for (let i = 0; i < base.length; i += 10) tens.push(base.slice(i, i + 10));
  return (
    <div className="setmap" aria-label="Carte du set : une case par numéro">
      {tens.map((group, g) => (
        <div className="ten" key={g}>
          <span className="ten-label num">{group[0].number}</span>
          <div className="cells">
            {group.map((c) => {
              const n = owned(c);
              return (
                <button
                  key={c.key}
                  className={`cell ${n > 0 ? "on" : ""} ${n > 1 ? "many" : ""} ${selected === c.key ? "sel" : ""}`}
                  title={`${code(c.set, c.number)} ${c.name}${n > 0 ? ` (×${n})` : " (manquante)"}`}
                  aria-label={`${code(c.set, c.number)} ${c.name}, ${n > 0 ? `${n} possédée(s)` : "manquante"}`}
                  onClick={() => select(c.key)}
                />
              );
            })}
          </div>
        </div>
      ))}
    </div>
  );
}
