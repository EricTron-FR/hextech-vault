import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useCards } from "./data";
import { byNumber, fold, matches, owned } from "./derive";
import { code, money } from "./format";
import { Icon } from "./icons";
import { usualFinish } from "./picker";
import { Thumb, useShell } from "./ui";

/** Jump anywhere: a card by name or number, or a screen. Arrows move, Enter goes. */
export function Search({ screens, onClose }: { screens: [string, string, string, string][]; onClose: () => void }) {
  const { cards } = useCards();
  const { select } = useShell();
  const go = useNavigate();
  const [query, setQuery] = useState("");
  const [at, setAt] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const q = useDeferredValue(query).trim();

  const pages = useMemo(() => (q ? screens.filter(([, label]) => fold(label).includes(fold(q))) : screens), [q, screens]);
  const found = useMemo(
    () =>
      q.length < 2
        ? []
        : cards
            .filter((c) => matches(c, q))
            // What is owned comes first, then the standard printings.
            .sort((a, b) => Number(owned(b) > 0) - Number(owned(a) > 0) || Number(b.base) - Number(a.base) || byNumber(a, b))
            .slice(0, 14),
    [cards, q],
  );
  const shownPages = q.length >= 2 ? pages.slice(0, 4) : pages;
  const items: (() => void)[] = [
    ...shownPages.map(([to]) => () => go(to)),
    ...found.map((c) => () => select(c.key)),
  ];

  useEffect(() => input.current?.focus(), []);
  useEffect(() => setAt(0), [q]);
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") onClose();
    else if (e.key === "ArrowDown") (e.preventDefault(), setAt((i) => Math.min(items.length - 1, i + 1)));
    else if (e.key === "ArrowUp") (e.preventDefault(), setAt((i) => Math.max(0, i - 1)));
    else if (e.key === "Enter" && items[at]) (items[at](), onClose());
  };

  return (
    <div className="veil" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-label="Recherche">
        <header>
          <input
            ref={input}
            className="input grow"
            style={{ fontSize: 16, padding: "9px 12px" }}
            type="search"
            placeholder="Une carte, un numéro (ogn 27), un écran…"
            aria-label="Rechercher une carte ou un écran"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={onKey}
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
          />
          <button className="btn ghost small" onClick={onClose} aria-label="Fermer">
            Échap
          </button>
        </header>
        <div className="body found">
          {shownPages.map(([to, label, glyph, hue], i) => (
            <button key={to} className={i === at ? "at" : ""} onMouseEnter={() => setAt(i)} onClick={() => (go(to), onClose())}>
              <span className="glyph" style={{ color: hue }}>
                <Icon name={glyph} size={18} />
              </span>
              <span className="grow">{label}</span>
              <span className="muted">écran</span>
            </button>
          ))}
          {found.map((c, j) => {
            const i = shownPages.length + j;
            return (
              <button key={c.key} className={i === at ? "at" : ""} onMouseEnter={() => setAt(i)} onClick={() => (select(c.key), onClose())}>
                <Thumb card={c} className="mini" />
                <span className="grow ellipsis">
                  {c.name}
                  <span className="muted num" style={{ marginLeft: 8, fontSize: 11.5 }}>
                    {code(c.set, c.number)}
                    {c.variant && c.variant !== "Standard" ? ` · ${c.variant}` : ""}
                  </span>
                </span>
                {owned(c) > 0 && <span className="tag gold">×{owned(c)}</span>}
                <span className="num muted">{money(c.finishes.find((f) => f.finish === usualFinish(c))?.price ?? null)}</span>
              </button>
            );
          })}
          {q.length >= 2 && items.length === 0 && <p className="muted" style={{ margin: 6 }}>Rien ne correspond.</p>}
        </div>
      </div>
    </div>
  );
}
