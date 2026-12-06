import { useDeferredValue, useEffect, useMemo, useState } from "react";
import { pullDraft, pushDraft, type DraftName } from "./drafts";
import type { Card, FinishName } from "./api";
import { byNumber, matches, owned } from "./derive";
import { code, money } from "./format";
import { linePrice, type TradeLine } from "./picks";
import { FINISH_LABEL } from "./ui";

/** A list kept on this device across visits and screens: a booster being typed, a trade being discussed. */
export function useDraft<T extends unknown[]>(name: DraftName, initial: T): [T, (v: T) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const raw = localStorage.getItem(`rb.draft.${name}`);
      return raw ? (JSON.parse(raw) as T) : initial;
    } catch {
      return initial;
    }
  });
  // Nothing on this device: take back what the Raspberry kept, if anything.
  useEffect(() => {
    if (value.length > 0) return;
    let gone = false;
    void pullDraft<T>(name).then((kept) => {
      if (!gone && Array.isArray(kept) && kept.length > 0) setValue((now) => (now.length === 0 ? kept : now));
    });
    return () => void (gone = true);
  }, []);
  return [
    value,
    (v: T) => {
      setValue(v);
      localStorage.setItem(`rb.draft.${name}`, JSON.stringify(v));
      pushDraft(name, v);
    },
  ];
}

/** Emptying a list takes two taps: the first one only asks. */
export function ClearButton({ onClear, disabled }: { onClear: () => void; disabled?: boolean }) {
  const [sure, setSure] = useState(false);
  return sure ? (
    <>
      <button className="btn danger" onClick={() => (setSure(false), onClear())} disabled={disabled}>
        Oui, tout effacer
      </button>
      <button className="btn ghost" onClick={() => setSure(false)}>
        Garder
      </button>
    </>
  ) : (
    <button className="btn ghost" onClick={() => setSure(true)} disabled={disabled}>
      Effacer la liste
    </button>
  );
}

/** The finish a card is most likely held in: its reference one, else the only one printed. */
export const usualFinish = (c: Card): FinishName => (c.finishes.find((f) => f.finish === c.baseFinish) ?? c.finishes[0])?.finish ?? "normal";

/** Adds one copy of a card to a list, on the line it already has there. */
export function addLine(lines: TradeLine[], card: Card): TradeLine[] {
  const finish = usualFinish(card);
  return lines.some((l) => l.key === card.key && l.finish === finish)
    ? lines.map((l) => (l.key === card.key && l.finish === finish ? { ...l, qty: l.qty + 1 } : l))
    : [...lines, { key: card.key, finish, qty: 1 }];
}

const rank = (c: Card) => (c.base ? 0 : c.finishes.some((f) => f.price !== null) ? 1 : 2);

/** Type a name or a number, pick the card. Enter takes the first one; the field empties for the next. */
export function CardPicker({ cards, onPick, placeholder, only }: { cards: Card[]; onPick: (c: Card) => void; placeholder: string; only?: (c: Card) => boolean }) {
  const [query, setQuery] = useState("");
  const q = useDeferredValue(query).trim();
  const found = useMemo(
    () => (q.length < 2 ? [] : cards.filter((c) => (!only || only(c)) && matches(c, q)).sort((a, b) => rank(a) - rank(b) || byNumber(a, b)).slice(0, 8)),
    [cards, q, only],
  );
  const pick = (c: Card) => {
    onPick(c);
    setQuery("");
  };
  return (
    <div className="picker">
      <input
        className="input"
        type="search"
        placeholder={placeholder}
        aria-label={placeholder}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && found[0] && pick(found[0])}
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
      />
      {q.length >= 2 && (
        <div className="picker-list">
          {found.length === 0 ? (
            <div className="muted" style={{ padding: "8px 10px" }}>Aucune carte ne correspond.</div>
          ) : (
            found.map((c) => (
              <button key={c.key} onClick={() => pick(c)}>
                <span className="num">{code(c.set, c.number)}</span>
                <span className="ellipsis grow">
                  {c.name}
                  {c.variant && c.variant !== "Standard" ? <span className="muted"> ({c.variant})</span> : null}
                </span>
                {owned(c) > 0 && <span className="tag gold">×{owned(c)}</span>}
                <span className="num muted">{money(c.finishes.find((f) => f.finish === usualFinish(c))?.price ?? null)}</span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}

/** The cards of a list, one per line: finish, quantity, price, and a way out. */
export function LineList({ lines, onChange, byKey, empty }: { lines: TradeLine[]; onChange: (l: TradeLine[]) => void; byKey: Map<string, Card>; empty: string }) {
  if (lines.length === 0) return <p className="muted" style={{ margin: "10px 2px" }}>{empty}</p>;
  const set = (i: number, patch: Partial<TradeLine>) => onChange(lines.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  return (
    <table className="table lines">
      <tbody>
        {lines.map((l, i) => {
          const c = byKey.get(l.key);
          const price = linePrice(l, byKey);
          const both = (c?.finishes.length ?? 0) > 1;
          return (
            <tr key={l.key + l.finish}>
              <td>
                <div className="ellipsis">{c?.name ?? l.key}</div>
                <div className="row wrap muted" style={{ fontSize: 11.5, gap: "2px 6px", marginTop: 2 }}>
                  <span className="num">{c ? code(c.set, c.number) : ""}</span>
                  {both ? (
                    <button className={`btn small ${l.finish === "foil" ? "foil-on" : ""}`} onClick={() => set(i, { finish: l.finish === "foil" ? "normal" : "foil" })} title="Changer de finition">
                      {FINISH_LABEL[l.finish]}
                    </button>
                  ) : (
                    <span>{FINISH_LABEL[l.finish]}</span>
                  )}
                </div>
              </td>
              <td>
                <span className="counter has">
                  <button onClick={() => (l.qty > 1 ? set(i, { qty: l.qty - 1 }) : onChange(lines.filter((_, j) => j !== i)))} aria-label="Un de moins">−</button>
                  <span className="num">{l.qty}</span>
                  <button onClick={() => set(i, { qty: l.qty + 1 })} aria-label="Un de plus">+</button>
                </span>
              </td>
              <td className="right num">{money(price === null ? null : price * l.qty)}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
