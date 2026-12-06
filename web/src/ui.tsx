import { createContext, useContext, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import type { Card, Lang } from "./api";
import { shiny } from "./derive";
import { money, pct, signed, trend } from "./format";

export function Money({ cents, className = "" }: { cents: number | null | undefined; className?: string }) {
  return <span className={`num ${className}`}>{money(cents)}</span>;
}

/** A signed amount in green or red. Only market moves deserve the colours. */
export function Delta({ cents, ratio }: { cents: number | null | undefined; ratio?: number }) {
  if (cents === null || cents === undefined) return <span className="num faint">—</span>;
  return (
    <span className={`num ${trend(cents)}`}>
      {signed(cents)}
      {ratio !== undefined && ratio !== 0 ? ` (${pct(ratio)})` : ""}
    </span>
  );
}

export function Progress({ value, total }: { value: number; total: number }) {
  const ratio = total > 0 ? Math.min(1, value / total) : 0;
  return (
    <div className={`bar ${total > 0 && value >= total ? "done" : ""}`}>
      <i style={{ width: `${ratio * 100}%` }} />
    </div>
  );
}

export function Domains({ list }: { list: string[] }) {
  return (
    <span className="row" style={{ gap: 3 }} title={list.join(", ")}>
      {list.map((d) => (
        <i key={d} className={`dot ${d}`} />
      ))}
    </span>
  );
}

const RARITY_SHAPE: Record<string, string> = {
  Common: "M6 1.5a4.5 4.5 0 1 0 0 9a4.5 4.5 0 0 0 0-9z",
  Uncommon: "M6 1.2 11 10H1z",
  Rare: "M6 .8 11.2 6 6 11.2.8 6z",
  Epic: "M6 .8 11.2 4.6 9.2 10.8H2.8L.8 4.6z",
  Showcase: "M6 .6 7.6 4.2 11.5 4.6 8.6 7.2 9.4 11 6 9.1 2.6 11 3.4 7.2.5 4.6 4.4 4.2z",
  Promo: "M2 2h8v8H2z",
};

/** Rarity as a shape as well as a colour: a circle, a triangle, a diamond, a pentagon, a star. */
export function Rarity({ value }: { value: string }) {
  return (
    <svg className={`rar ${value}`} viewBox="0 0 12 12" width="11" height="11" role="img" aria-label={value || "Rareté inconnue"}>
      <title>{value}</title>
      <path d={RARITY_SHAPE[value] ?? RARITY_SHAPE.Promo} />
    </svg>
  );
}

/** A tiny line, for the set index in a table row. */
export function Spark({ values, width = 84, height = 20 }: { values: number[]; width?: number; height?: number }) {
  if (values.length < 2) return <span className="faint num">—</span>;
  const min = Math.min(...values);
  const max = Math.max(...values);
  if (max === min) return <span className="faint num">—</span>;
  const span = max - min;
  const pts = values.map((v, i) => `${(i / (values.length - 1)) * width},${height - 2 - ((v - min) / span) * (height - 4)}`).join(" ");
  const cls = values[values.length - 1] >= values[0] ? "var(--up)" : "var(--down)";
  return (
    <svg width={width} height={height} aria-hidden>
      <polyline points={pts} fill="none" stroke={cls} strokeWidth="1.2" />
    </svg>
  );
}

export function Seg<T extends string>({ value, onChange, options }: { value: T; onChange: (v: T) => void; options: [T, string][] }) {
  return (
    <div className="seg" role="tablist">
      {options.map(([v, label]) => (
        <button key={v} className={v === value ? "on" : ""} onClick={() => onChange(v)} role="tab" aria-selected={v === value}>
          {label}
        </button>
      ))}
    </div>
  );
}

export function Counter({ value, onAdd, onRemove, busy }: { value: number; onAdd: () => void; onRemove: () => void; busy?: boolean }) {
  return (
    <span className={`counter ${value > 0 ? "has" : ""}`}>
      <button onClick={onRemove} disabled={busy || value <= 0} aria-label="Retirer un exemplaire">
        −
      </button>
      <span className="num">{value}</span>
      <button onClick={onAdd} disabled={busy} aria-label="Ajouter un exemplaire">
        +
      </button>
    </span>
  );
}

/** How long to wait before asking again for a picture that did not come (the server restarting, the network dropping). */
const RETRY_MS = [2000, 6000, 20000];

export function Thumb({ card, className = "art" }: { card: Card; className?: string }) {
  const [src, setSrc] = useState(card.thumb || card.img);
  const [tries, setTries] = useState(0);
  const [waiting, setWaiting] = useState(false);
  useEffect(() => {
    setSrc(card.thumb || card.img);
    setTries(0);
    setWaiting(false);
  }, [card.thumb, card.img]);
  // A picture that failed is asked for again a few times: one missed answer must not leave a blank card until the page is reloaded.
  useEffect(() => {
    if (!waiting) return;
    const t = setTimeout(() => {
      setSrc(card.thumb || card.img);
      setTries((n) => n + 1);
      setWaiting(false);
    }, RETRY_MS[tries]);
    return () => clearTimeout(t);
  }, [waiting, tries, card.thumb, card.img]);
  const [foil] = usePref<"on" | "off">("foil", "on");
  if (!src || waiting) return <div className="noart">{card.name}</div>;
  const picture = (
    <img
      key={tries}
      className={className}
      src={src}
      alt={card.name}
      loading="lazy"
      decoding="async"
      onError={() => {
        if (src !== card.img && card.img) return setSrc(card.img);
        if (tries < RETRY_MS.length) return setWaiting(true);
        setSrc("");
      }}
    />
  );
  // A foil keeps its picture and gets a sheen laid over it; the small pictures of lists stay plain.
  if (foil === "off" || className !== "art" || !shiny(card)) return picture;
  return (
    <span className="foil">
      {picture}
      <span className="sheen" aria-hidden="true" />
    </span>
  );
}

/** A value remembered on this device. */
const prefListeners = new Set<() => void>();
const subscribePrefs = (fn: () => void) => {
  prefListeners.add(fn);
  return () => void prefListeners.delete(fn);
};

/** Shared by every component that reads it: changing the language in one place changes it everywhere. */
export function usePref<T extends string>(name: string, initial: T): [T, (v: T) => void] {
  const value = useSyncExternalStore(subscribePrefs, () => (localStorage.getItem(`rb.${name}`) as T | null) ?? initial);
  return [
    value,
    (v: T) => {
      localStorage.setItem(`rb.${name}`, v);
      prefListeners.forEach((fn) => fn());
    },
  ];
}

export const useLang = () => usePref<Lang>("lang", "EN");

export type Origin = "saisie" | "booster" | "achat" | "échange" | "cadeau";
/** Where the next cards come from; written on each entry of the journal. */
export const useOrigin = () => usePref<Origin>("origin", "saisie");
const ORIGINS: [Origin, string][] = [["saisie", "Sans précision"], ["booster", "Booster"], ["achat", "Achat"], ["échange", "Échange"], ["cadeau", "Cadeau"]];

export function OriginSelect() {
  const [origin, setOrigin] = useOrigin();
  return (
    <select className="input" value={origin} onChange={(e) => setOrigin(e.target.value as Origin)} aria-label="Origine des cartes ajoutées" title="Origine des cartes ajoutées">
      {ORIGINS.map(([v, label]) => (
        <option key={v} value={v}>
          {label}
        </option>
      ))}
    </select>
  );
}

export function LangSelect({ value, onChange }: { value: Lang; onChange: (l: Lang) => void }) {
  return <Seg value={value} onChange={onChange} options={[["EN", "EN"], ["FR", "FR"], ["ZH", "ZH"]]} />;
}

// ---- app-wide: the selected card, the quick entry, the toast

interface Shell {
  selected: string | null;
  select: (key: string | null) => void;
  openQuick: () => void;
  toast: (message: string, action?: { label: string; run: () => void }) => void;
}

export const ShellContext = createContext<Shell>({ selected: null, select: () => {}, openQuick: () => {}, toast: () => {} });
export const useShell = () => useContext(ShellContext);

export function useToast() {
  const [toast, setToast] = useState<{ message: string; action?: { label: string; run: () => void } } | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const show = (message: string, action?: { label: string; run: () => void }) => {
    window.clearTimeout(timer.current);
    setToast({ message, action });
    timer.current = window.setTimeout(() => setToast(null), action ? 8000 : 3500);
  };
  const node: ReactNode = toast && (
    <div className="toast" role="status">
      <span>{toast.message}</span>
      {toast.action && (
        <button
          className="btn small"
          onClick={() => {
            toast.action?.run();
            setToast(null);
          }}
        >
          {toast.action.label}
        </button>
      )}
    </div>
  );
  return { show, node };
}

export function Loading({ error }: { error?: unknown }) {
  if (error) return <p className="empty error">{error instanceof Error ? error.message : "Erreur"}</p>;
  return <p className="empty">Chargement…</p>;
}

export const FINISH_LABEL = { normal: "Non-foil", foil: "Foil" } as const;
