import type React from "react";
import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, api, useBinders, useSets, useWrite, type Binder, type Card } from "../api";
import { bySetOrder, moveBefore, pageCount, pocketsOf, shift } from "../binder";
import { useCards } from "../data";
import { byNumber, matches, owned, refPrice } from "../derive";
import { FilterBar, NO_FILTER, filtering, passes } from "../filters";
import { code, money } from "../format";
import { Loading, Money, Thumb, useShell } from "../ui";
import { pngName, sharePng, sheetPng } from "../sheet";
import { printing, regional } from "./Wishlist";

const SHOWN = 30;
/** How long a page takes to turn; the same as the animation in styles.css. */
const TURN_MS = 700;
/** Pages offered, pockets across × down. */
const GRIDS = [[2, 2], [3, 3], [4, 3], [4, 4], [5, 5], [6, 6]];

/** Binders: named choices of cards, leafed through like the real thing. */
export function Binders() {
  const binders = useBinders();
  const { byKey } = useCards();
  const go = useNavigate();
  const [name, setName] = useState("");
  const create = useWrite((n: string) => api.createBinder(n));
  if (!binders.data) return <div className="page"><Loading error={binders.error} /></div>;
  const submit = () => create.mutate(name.trim() || "Nouveau classeur", { onSuccess: (b) => go(`/classeurs/${b.id}#ranger`) });
  return (
    <div className="page">
      <div className="head">
        <h1>Classeurs</h1>
        <input className="input" placeholder="Nom du classeur" value={name} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && submit()} />
        <button className="btn primary" onClick={submit} disabled={create.isPending}>
          Créer
        </button>
      </div>
      {binders.data.length === 0 ? (
        <p className="empty">Aucun classeur. Crée par exemple « Alt », range-y tes cartes, puis feuillette-le page par page.</p>
      ) : (
        <div className="shelf">
          {binders.data.map((b) => {
            const size = b.cols * b.rows;
            return (
              <Link key={b.id} to={`/classeurs/${b.id}`} className="shelf-item">
                {/* The first page as it is: the binder is told apart by what is in it. */}
                <div className="shelf-page" style={{ gridTemplateColumns: `repeat(${b.cols}, minmax(0, 1fr))` }}>
                  {pocketsOf(b.cards, 0, size).map((k, i) => {
                    const c = k ? byKey.get(k) : undefined;
                    return c ? <Thumb key={i} card={c} /> : <span key={i} className="pocket" />;
                  })}
                </div>
                <div className="shelf-name ellipsis">{b.name}</div>
                <div className="shelf-facts muted">
                  <span className="num">
                    {b.cards.length} cartes, {pageCount(b.cards.length, size)} p. de {b.cols} × {b.rows}
                  </span>
                  <Money cents={b.cards.reduce((n, k) => n + ((byKey.get(k) && refPrice(byKey.get(k)!)) ?? 0), 0)} />
                </div>
              </Link>
            );
          })}
        </div>
      )}
    </div>
  );
}

/** Two pages side by side on a wide screen, one on a phone. */
function useSpread(): number {
  const query = "(max-width: 860px)";
  const [narrow, setNarrow] = useState(() => window.matchMedia(query).matches);
  useEffect(() => {
    const m = window.matchMedia(query);
    const on = () => setNarrow(m.matches);
    m.addEventListener("change", on);
    return () => m.removeEventListener("change", on);
  }, []);
  return narrow ? 1 : 2;
}

export function BinderDetail() {
  const id = Number(useParams().id);
  const binders = useBinders();
  const { cards, byKey, isLoading } = useCards();
  const { select, selected, toast } = useShell();
  const go = useNavigate();
  const save = useWrite(api.saveBinder);
  const remove = useWrite(api.deleteBinder);
  const [editing, setEditing] = useState(() => window.location.hash === "#ranger");
  const [confirming, setConfirming] = useState(false);
  const [query, setQuery] = useState("");
  const [mine, setMine] = useState(true);
  const [filters, setFilters] = useState(NO_FILTER);
  const sets = useSets();
  const [view, setView] = useState(0); // index of the spread shown
  const [held, setHeld] = useState<string | null>(null); // the card picked up, waiting for its new pocket
  const [drawing, setDrawing] = useState(false);
  const q = useDeferredValue(query).trim();
  const spread = useSpread();
  const touch = useRef<number | null>(null);
  const binder = binders.data?.find((b) => b.id === id);
  const cols = binder?.cols ?? 3;
  const size = cols * (binder?.rows ?? 3);
  const pages = pageCount(binder?.cards.length ?? 0, size);
  const views = Math.ceil(pages / spread);
  const at = Math.min(view, views - 1);
  // A page being turned: the view it leaves and the way it goes. The leaf lasts as long as its animation.
  const [flip, setFlip] = useState<{ from: number; dir: 1 | -1 } | null>(null);
  const turn = (by: number) => {
    const next = Math.max(0, Math.min(views - 1, at + by));
    if (next === at) return;
    if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) setFlip({ from: at, dir: next > at ? 1 : -1 });
    setView(next);
  };
  // The pictures of the pages before and after are asked for ahead, so a page never arrives blank.
  const around = (binder?.cards ?? []).slice(Math.max(0, (at - 1) * spread * size), (at + 2) * spread * size).join();
  useEffect(() => {
    for (const k of around ? around.split(",") : []) {
      const c = byKey.get(k);
      if (c && (c.thumb || c.img)) new Image().src = c.thumb || c.img;
    }
  }, [around, byKey]);
  useEffect(() => {
    if (!flip) return;
    const t = setTimeout(() => setFlip(null), TURN_MS);
    return () => clearTimeout(t);
  }, [flip]);

  // The arrow keys turn the pages, unless a field is being typed in.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT")) return;
      if (e.key === "ArrowLeft") turn(-1);
      if (e.key === "ArrowRight") turn(1);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const inside = useMemo(() => new Set(binder?.cards ?? []), [binder]);
  const found = useMemo(
    // A filter alone is enough to list cards: "my Epic cards of Origins" needs no name.
    () => (q.length < 2 && !filtering(filters) ? [] : cards.filter((c) => (mine ? owned(c) > 0 : !regional(c) || owned(c) > 0) && passes(c, filters) && matches(c, q.length < 2 ? "" : q)).sort(byNumber)),
    [cards, q, mine, filters],
  );
  // The cards outside the base sets that are owned and not yet in this binder: the "alt" of the collection.
  const alts = useMemo(() => cards.filter((c) => !c.base && owned(c) > 0 && !inside.has(c.key)).sort(byNumber), [cards, inside]);

  if (!binders.data || isLoading) return <div className="page"><Loading error={binders.error} /></div>;
  if (!binder) return <div className="page"><Loading error={new Error("Classeur introuvable.")} /></div>;

  const failed = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const write = (next: Binder, then?: () => void) => save.mutate(next, { onError: failed, onSuccess: then });
  const setCards = (list: string[], then?: () => void) => write({ ...binder, cards: list }, then);
  // Release order of the sets (OGN, then SFD…), the ones without a date after; inside a set, by number.
  const sortBySet = () => {
    const order = [...(sets.data ?? [])].sort((x, y) => (x.releasedOn || "9999").localeCompare(y.releasedOn || "9999") || x.code.localeCompare(y.code)).map((x) => x.code);
    const sorted = bySetOrder(binder.cards, new Map(cards.map((c) => [c.key, c])), order);
    if (sorted.join() === binder.cards.join()) return toast("Le classeur est déjà dans cet ordre.");
    setCards(sorted, () => toast("Classeur trié par set et numéro."));
  };
  const add = (keys: string[]) => {
    const list = [...binder.cards, ...keys.filter((k) => !inside.has(k))];
    setCards(list, () => setView(Math.ceil(pageCount(list.length, size) / spread) - 1));
  };
  const inBinder = binder.cards.flatMap((k) => (byKey.get(k) ? [byKey.get(k)!] : []));
  // One copy per pocket at its quote, owned or not: the value of the binder as it is shown.
  const value = inBinder.reduce((n, c) => n + (refPrice(c) ?? 0), 0);
  const first = at * spread;

  // Moving a card: drag it onto another pocket, or touch it then touch where it goes. It lands before the card there.
  const drop = (key: string | null, before: string | null) => {
    setHeld(null);
    if (key && key !== before) setCards(moveBefore(binder.cards, key, before));
  };
  const touchCard = (key: string) => {
    if (!editing) return select(key);
    if (held === null) return setHeld(key);
    drop(held, key);
  };
  const png = async () => {
    setDrawing(true);
    try {
      const day = new Date().toLocaleDateString("fr-FR");
      const blob = await sheetPng(binder.name, `${inBinder.length} cartes · ${money(value)} · ${day}`, inBinder.map((c) => ({ card: c, price: refPrice(c) })));
      if ((await sharePng(blob, pngName(binder.name))) === "saved") toast("Image enregistrée dans les téléchargements.");
    } catch (e) {
      toast(e instanceof Error ? e.message : "L'image n'a pas pu être créée.");
    } finally {
      setDrawing(false);
    }
  };

  const pocket = (key: string | null, i: number) => {
    const c = key ? byKey.get(key) : undefined;
    const target = editing ? { onDragOver: (e: React.DragEvent) => e.preventDefault(), onDrop: (e: React.DragEvent) => (e.preventDefault(), drop(e.dataTransfer.getData("text/plain") || held, c ? c.key : null)) } : {};
    if (!c) return <div key={i} className={`pocket ${held ? "open" : ""}`} {...target} onClick={() => held && drop(held, null)} />;
    return (
      <div key={c.key} className={`tile ${selected === c.key ? "sel" : ""} ${held === c.key ? "held" : ""}`} {...target}>
        <div
          onClick={() => touchCard(c.key)}
          role="button"
          tabIndex={0}
          onKeyDown={(e) => e.key === "Enter" && touchCard(c.key)}
          draggable={editing}
          onDragStart={(e) => {
            e.dataTransfer.setData("text/plain", c.key);
            e.dataTransfer.effectAllowed = "move";
          }}
        >
          <Thumb card={c} />
        </div>
        <div className="foot">
          <span className="num">{code(c.set, c.number)}</span>
          <span className="num price">{money(refPrice(c))}</span>
        </div>
        {editing && (
          <div className="pocket-tools">
            <button className="btn small" aria-label={`Avancer ${c.name} d'une pochette`} onClick={() => setCards(shift(binder.cards, c.key, -1))}>
              ◀
            </button>
            <button className="btn small" aria-label={`Retirer ${c.name} du classeur`} onClick={() => setCards(binder.cards.filter((k) => k !== c.key))}>
              ✕
            </button>
            <button className="btn small" aria-label={`Reculer ${c.name} d'une pochette`} onClick={() => setCards(shift(binder.cards, c.key, 1))}>
              ▶
            </button>
          </div>
        )}
      </div>
    );
  };

  const sheet = ([n, role]: [number, string]) => (
    <div key={n} className={`book-page ${spread === 2 && n % 2 ? "r" : "l"} ${role}`} style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }}>
      {n >= 0 && n < pages ? pocketsOf(binder.cards, n, size).map(pocket) : null}
    </div>
  );
  // The open book. While a page turns, the pages that leave stay on screen: one lies still under the leaf ("cover"), one
  // stands up to the spine ("out"), then the page that arrives lies down from the spine ("in"). Each page keeps its
  // element from start to end (its key is its number), so no picture is drawn again when the turn is over.
  const leaves = () => {
    const was = flip && flip.from !== at ? flip.from * spread : null;
    const fwd = flip?.dir === 1;
    const shown: [number, string][] =
      was === null
        ? Array.from({ length: spread }, (_, p) => [first + p, ""])
        : spread === 1
          ? fwd
            ? [[first, ""], [was, "leaf out"]]
            : [[was, ""], [first, "leaf in"]]
          : fwd
            ? [[was, "cover at-l"], [was + 1, "leaf out at-r"], [first, "leaf in at-l"], [first + 1, ""]]
            : [[was, "leaf out at-l"], [was + 1, "cover at-r"], [first, ""], [first + 1, "leaf in at-r"]];
    return shown.sort((x, y) => x[0] - y[0]).map(sheet);
  };

  return (
    <div className="page">
      <div className="head">
        <Link to="/classeurs" className="muted">
          Classeurs /
        </Link>
        <input
          key={binder.name}
          className="input title"
          defaultValue={binder.name}
          aria-label="Nom du classeur"
          style={{ marginRight: "auto", fontWeight: 600, fontSize: 16, minWidth: 140 }}
          onBlur={(e) => e.target.value.trim() && e.target.value.trim() !== binder.name && write({ ...binder, name: e.target.value.trim() })}
          onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
        />
        <button className="btn" onClick={png} disabled={drawing || inBinder.length === 0}>
          {drawing ? "Image…" : "Image PNG"}
        </button>
        <button className={`btn ${editing ? "primary" : ""}`} onClick={() => (setHeld(null), setEditing(!editing))}>
          {editing ? "Terminé" : "Ranger des cartes"}
        </button>
        {confirming ? (
          <>
            <button className="btn" onClick={() => remove.mutate(binder.id, { onSuccess: () => go("/classeurs"), onError: failed })}>
              Supprimer vraiment
            </button>
            <button className="btn ghost" onClick={() => setConfirming(false)}>
              Annuler
            </button>
          </>
        ) : (
          <button className="btn ghost" onClick={() => setConfirming(true)}>
            Supprimer
          </button>
        )}
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Cartes</span>
          <span className="num">{inBinder.length}</span>
        </div>
        <div className="stat">
          <span className="label">Pages</span>
          <span className="num">{pages}</span>
        </div>
        <div className="stat">
          <span className="label">Valeur</span>
          <Money cents={value} />
        </div>
      </div>

      {editing && (
        <section className="block" style={{ padding: 14, marginBottom: 18 }}>
          <div className="row wrap" style={{ gap: 10 }}>
            <input
              className="input grow"
              style={{ minWidth: 200 }}
              type="search"
              placeholder="Chercher une carte à ranger : nom, OGN-027…"
              aria-label="Chercher une carte à ranger dans le classeur"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <FilterBar cards={cards} value={filters} onChange={setFilters} />
            <label className="row muted" style={{ gap: 6 }}>
              <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} />
              Seulement mes cartes
            </label>
            <select
              className="input"
              aria-label="Pochettes par page"
              title="Pochettes par page"
              value={`${binder.cols}x${binder.rows}`}
              onChange={(e) => {
                const [c, r] = e.target.value.split("x").map(Number);
                setView(0);
                write({ ...binder, cols: c, rows: r });
              }}
            >
              {GRIDS.some(([c, r]) => c === binder.cols && r === binder.rows) ? null : (
                <option value={`${binder.cols}x${binder.rows}`}>
                  Page de {binder.cols} × {binder.rows}
                </option>
              )}
              {GRIDS.map(([c, r]) => (
                <option key={`${c}x${r}`} value={`${c}x${r}`}>
                  Page de {c} × {r} ({c * r} pochettes)
                </option>
              ))}
            </select>
            {binder.cards.length > 1 && (
              <button className="btn" onClick={sortBySet} disabled={save.isPending} title="Les sets dans leur ordre de sortie, puis les cartes par numéro">
                Trier par set et numéro
              </button>
            )}
            {alts.length > 0 && (
              <button className="btn" onClick={() => add(alts.map((c) => c.key))} disabled={save.isPending}>
                Ranger mes {alts.length} cartes hors set possédées
              </button>
            )}
          </div>
          {(q.length >= 2 || filtering(filters)) && (
            <>
              <div className="row wrap" style={{ margin: "12px 0 10px" }}>
                <span className="muted">{found.length === 0 ? (mine ? "Aucune de tes cartes ne correspond." : "Aucune carte ne correspond.") : `${found.length} cartes`}</span>
                {found.some((c) => !inside.has(c.key)) && (
                  <button className="btn small" onClick={() => add(found.filter((c) => !inside.has(c.key)).map((c) => c.key))} disabled={save.isPending}>
                    Ranger les {found.filter((c) => !inside.has(c.key)).length} d'un coup
                  </button>
                )}
              </div>
              <div className="wish-grid small">
                {found.slice(0, SHOWN).map((c: Card) => (
                  <div key={c.key} className={`tile ${owned(c) === 0 ? "missing" : ""}`}>
                    <div onClick={() => select(c.key)}>
                      <Thumb card={c} />
                    </div>
                    <div className="foot">
                      <span className="num">{code(c.set, c.number)}</span>
                    </div>
                    <div className="ellipsis wish-name muted">{printing(c) || "Standard"}</div>
                    {inside.has(c.key) ? (
                      <button className="btn small wish-on" onClick={() => setCards(binder.cards.filter((k) => k !== c.key))}>
                        ✓ Rangée
                      </button>
                    ) : (
                      <button className="btn small" onClick={() => add([c.key])}>
                        + Ranger
                      </button>
                    )}
                  </div>
                ))}
              </div>
              {found.length > SHOWN && <p className="muted" style={{ marginTop: 10 }}>{found.length - SHOWN} autres cartes : précise la recherche.</p>}
            </>
          )}
        </section>
      )}

      {editing && inBinder.length > 1 && (
        <p className="muted" style={{ margin: "0 0 12px", textAlign: "center" }}>
          {held ? `${byKey.get(held)?.name ?? "Carte"} en main : touche la pochette où la poser (tu peux tourner les pages).` : "Pour déplacer une carte : fais-la glisser, ou touche-la puis touche sa nouvelle place."}
        </p>
      )}
      {inBinder.length === 0 && !editing ? (
        <p className="empty">
          Ce classeur est vide.{" "}
          <button className="btn small" onClick={() => setEditing(true)}>
            Ranger des cartes
          </button>
        </p>
      ) : (
        <>
          <div
            className={`book ${spread === 1 ? "single" : ""} ${cols >= 5 ? "dense" : ""} ${cols >= 4 ? "snug" : ""}`}
            style={{ maxWidth: spread * (cols * 152 + 28) }}
            onTouchStart={(e) => (touch.current = e.touches[0].clientX)}
            onTouchEnd={(e) => {
              const dx = e.changedTouches[0].clientX - (touch.current ?? e.changedTouches[0].clientX);
              if (Math.abs(dx) > 60) turn(dx < 0 ? 1 : -1);
              touch.current = null;
            }}
          >
            {leaves()}
          </div>
          <div className="book-nav">
            <button className="btn" onClick={() => turn(-1)} disabled={at === 0} aria-label="Page précédente">
              ‹
            </button>
            <span className="num muted">
              {spread === 1 || first + 2 > pages ? `Page ${first + 1}` : `Pages ${first + 1}–${first + 2}`} sur {pages}
            </span>
            <button className="btn" onClick={() => turn(1)} disabled={at >= views - 1} aria-label="Page suivante">
              ›
            </button>
          </div>
        </>
      )}
    </div>
  );
}
