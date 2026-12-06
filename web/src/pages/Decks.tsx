import { Fragment, useDeferredValue, useMemo, useState } from "react";
import { copyText } from "../copy";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, api, useDecks, useWishes, useWrite, type Card, type Deck, type DeckCard, type Zone } from "../api";
import { useCards } from "../data";
import { deckLines, matches, printingsOf, withPrinting, type DeckLine } from "../derive";
import { code } from "../format";
import { deckStats } from "../deckstats";
import { HAND, MULLIGAN, mainDeck, mulligan, odds, shuffled } from "../hand";
import { deckText, parseDeckText, resolveDeck } from "../decktext";
import { Counter, Domains, Loading, Money, Seg, Thumb, useShell } from "../ui";
import { pngName, sharePng, sheetPng } from "../sheet";
import { Games, Legality, Notes, Plans, SharedCards, Versions } from "./DeckLife";

/** The parts of a deck, in the order of a deck list, with the size each one must reach. */
const ZONES: [Zone, string, number][] = [
  ["champion", "Champion", 1],
  ["main", "Deck principal", 39],
  ["battlefield", "Champs de bataille", 3],
  ["runes", "Runes", 12],
  ["side", "Réserve", 10], // 10 at most since the tournament rules of July 2026 (8 before)
];

export function Decks() {
  const decks = useDecks();
  const { cards } = useCards();
  const go = useNavigate();
  const [name, setName] = useState("");
  const create = useWrite((n: string) => api.createDeck(n));
  const save = useWrite(api.saveDeck);
  const [importing, setImporting] = useState(false);
  const byKey = new Map(cards.map((c) => [c.key, c]));
  if (!decks.data) return <div className="page"><Loading error={decks.error} /></div>;
  const submit = () => create.mutate(name.trim() || "Nouveau deck", { onSuccess: (d) => go(`/decks/${d.id}`) });
  const bring = (r: { legend: string; cards: DeckCard[] }) =>
    create.mutate(name.trim() || byKey.get(r.legend)?.name || "Deck importé", {
      onSuccess: (d) => save.mutate({ id: d.id, name: name.trim() || byKey.get(r.legend)?.name || "Deck importé", legend: r.legend, cards: r.cards }, { onSuccess: () => go(`/decks/${d.id}`), onError: () => go(`/decks/${d.id}`) }),
    });
  return (
    <div className="page">
      <div className="head">
        <h1>Decks</h1>
        <input className="input" placeholder="Nom du deck" value={name} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && submit()} />
        <button className="btn primary" onClick={submit} disabled={create.isPending}>
          Créer
        </button>
        <button className="btn" onClick={() => setImporting(!importing)}>
          Importer une liste
        </button>
      </div>
      {importing && <ImportBox cards={cards} action="Créer le deck" busy={create.isPending || save.isPending} onImport={bring} onClose={() => setImporting(false)} />}
      {decks.data.length === 0 ? (
        <p className="empty">Aucun deck. Un deck indique ce que tu possèdes déjà et ce qu'il reste à acheter.</p>
      ) : (
        <div className="shelf">
          {decks.data.map((d) => {
            const lines = deckLines(d, cards);
            const legend = byKey.get(d.legend);
            const champion = byKey.get(d.cards.find((c) => c.zone === "champion")?.key ?? "");
            const missing = lines.reduce((n, l) => n + l.missing, 0);
            return (
              <Link key={d.id} to={`/decks/${d.id}`} className="shelf-item">
                <div className="deck-cover">
                  {legend ? <Thumb card={legend} /> : <div className="noart">Légende à choisir</div>}
                  {champion ? <Thumb card={champion} /> : <div className="noart">Champion à choisir</div>}
                </div>
                <span className="shelf-name ellipsis">{d.name}</span>
                <span className="shelf-facts muted">
                  <span>
                    <span className="num">{lines.reduce((n, l) => n + l.qty, 0) + (legend ? 1 : 0)}</span> cartes
                    {missing > 0 && <>, <span className="num lack">{missing}</span> manquantes</>}
                  </span>
                  {missing > 0 && <Money cents={lines.reduce((n, l) => n + l.cost, 0)} />}
                </span>
              </Link>
            );
          })}
        </div>
      )}
      <SharedCards decks={decks.data} cards={cards} />
    </div>
  );
}

/** Paste a list (Piltover Archive format): the names become cards, the unknown ones are told. */
function ImportBox({ cards, action, busy, onImport, onClose }: { cards: Card[]; action: string; busy: boolean; onImport: (r: { legend: string; cards: DeckCard[] }) => void; onClose: () => void }) {
  const [text, setText] = useState("");
  const read = useMemo(() => resolveDeck(parseDeckText(text), cards), [text, cards]);
  const count = read.cards.reduce((n, c) => n + c.qty, 0) + (read.legend ? 1 : 0);
  return (
    <section className="block" style={{ padding: 14, marginBottom: 18 }}>
      <textarea
        className="input"
        style={{ width: "100%", minHeight: 190, fontFamily: "var(--mono)", fontSize: 12.5, resize: "vertical" }}
        placeholder={"Colle ici une liste, par exemple l'export de Piltover Archive :\n\nLegend:\n1 Rek'Sai, Void Burrower\n\nMainDeck:\n3 Falling Star\n…"}
        aria-label="Liste de deck à importer"
        value={text}
        onChange={(e) => setText(e.target.value)}
        autoFocus
      />
      {read.unknown.length > 0 && (
        <p style={{ margin: "10px 0 0", color: "var(--danger)" }}>
          Introuvables au catalogue, laissées de côté : {read.unknown.join(", ")}
        </p>
      )}
      <div className="row wrap" style={{ marginTop: 10 }}>
        <button className="btn primary" disabled={busy || count === 0} onClick={() => onImport(read)}>
          {action}
          {count > 0 && <> · <span className="num">{count}</span> cartes</>}
        </button>
        <button className="btn ghost" onClick={onClose}>
          Fermer
        </button>
      </div>
    </section>
  );
}

const TYPES: [string, string][] = [
  ["", "Tout"],
  ["Unit", "Unités"],
  ["Spell", "Sorts"],
  ["Gear", "Équipements"],
  ["Rune", "Runes"],
  ["Battlefield", "Champs"],
  ["Legend", "Légendes"],
];
const BROWSE = 60;

/** The deck editor: the cards to pick from on one side, the list being built on the other. */
export function DeckDetail() {
  const id = Number(useParams().id);
  const decks = useDecks();
  const { cards, isLoading } = useCards();
  const { select, toast } = useShell();
  const go = useNavigate();
  const wishes = useWishes();
  const wishAll = useWrite(async (list: [string, number][]) => {
    for (const [key, qty] of list) {
      const had = wishes.data?.find((w) => w.key === key);
      await api.wish(key, Math.max(qty, had?.qty ?? 0), had?.reason ?? "", had?.maxCents ?? null);
    }
  });
  const save = useWrite(api.saveDeck);
  const remove = useWrite(api.deleteDeck);
  const [query, setQuery] = useState("");
  const [type, setType] = useState("");
  const [inDomains, setInDomains] = useState(true);
  const [target, setTarget] = useState<"main" | "side">("main");
  const [pane, setPane] = useState<"deck" | "cards">("deck");
  const [editing, setEditing] = useState<boolean | null>(null); // null = not chosen yet: an empty deck opens ready to be filled
  const [importing, setImporting] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [view, setView] = useState<"cards" | "stats" | "games" | "plans" | "versions" | "notes">("cards");
  const [drawing, setDrawing] = useState(false);
  const copyDeck = useWrite((d: Deck) => api.copyDeck(d, `${d.name} (copie)`));
  const [arting, setArting] = useState(""); // "zone:key" of the line whose illustration is being chosen
  const q = useDeferredValue(query);
  const deck = decks.data?.find((d) => d.id === id);
  const byKey = useMemo(() => new Map(cards.map((c) => [c.key, c])), [cards]);
  const legend = deck?.legend ? byKey.get(deck.legend) : undefined;

  // One tile per card name: the standard printing when there is one. Tokens are not deck cards.
  const pool = useMemo(() => {
    const seen = new Map<string, Card>();
    for (const c of cards) {
      if (c.supertype === "Token") continue;
      const had = seen.get(c.name);
      if (!had || (c.base && !had.base)) seen.set(c.name, c);
    }
    return [...seen.values()].sort((a, b) => (a.energy ?? 99) - (b.energy ?? 99) || a.name.localeCompare(b.name));
  }, [cards]);
  const allowed = legend?.domains ?? [];
  const found = useMemo(
    () => pool.filter((c) => (!type || c.type === type) && (!inDomains || allowed.length === 0 || c.type === "Legend" || c.domains.every((d) => allowed.includes(d))) && matches(c, q)),
    [pool, type, inDomains, allowed.join(","), q],
  );

  if (!decks.data || isLoading) return <div className="page"><Loading error={decks.error} /></div>;
  if (!deck) return <div className="page"><Loading error={new Error("Deck introuvable.")} /></div>;

  const fail = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const write = (next: Deck, then?: () => void) => save.mutate(next, { onError: fail, onSuccess: then });
  const inDeck = (name: string) => deck.cards.filter((c) => c.zone !== "runes" && byKey.get(c.key)?.name === name).reduce((n, c) => n + c.qty, 0);
  const bump = (key: string, zone: Zone, delta: number) => {
    const card = byKey.get(key);
    if (delta > 0 && card) {
      // Three copies of a card at most, champion, main deck and reserve together; one of each battlefield. Runes are free.
      const cap = zone === "runes" ? Infinity : zone === "battlefield" ? 1 : 3;
      if (inDeck(card.name) + delta > cap) return toast(cap === 1 ? `${card.name} : un seul exemplaire par champ de bataille.` : `${card.name} : 3 exemplaires au plus.`);
    }
    const line = deck.cards.find((c) => c.key === key && c.zone === zone);
    const next = line ? deck.cards.map((c) => (c === line ? { ...c, qty: c.qty + delta } : c)).filter((c) => c.qty > 0) : delta > 0 ? [...deck.cards, { key, zone, qty: delta }] : deck.cards;
    write({ ...deck, cards: next });
  };
  const pick = (c: Card) => {
    if (c.type === "Legend") return write({ ...deck, legend: c.key });
    bump(c.key, c.type === "Rune" ? "runes" : c.type === "Battlefield" ? "battlefield" : target, 1);
  };
  // The chosen champion: one copy leaves the main deck for the champion slot; the former champion goes back.
  const crown = (key: string) => {
    let next = deck.cards.flatMap((c) => (c.zone === "champion" ? [{ ...c, zone: "main" as Zone }] : [c]));
    next = next.flatMap((c) => (c.key === key && c.zone === "main" ? (c.qty > 1 ? [{ ...c, qty: c.qty - 1 }] : []) : [c]));
    const merged: DeckCard[] = [];
    for (const c of next) {
      const same = merged.find((m) => m.key === c.key && m.zone === c.zone);
      if (same) same.qty += c.qty;
      else merged.push({ ...c });
    }
    write({ ...deck, cards: [{ key, zone: "champion", qty: 1 }, ...merged] });
  };
  const copy = async () => {
    const text = deckText(deck, cards);
    if (await copyText(text)) toast("Liste copiée, au format Piltover Archive.");
    else toast("Copie refusée par le navigateur.");
  };

  // The illustration of a line: any printing of the same name. Owning one counts for all, so this only changes what is shown.
  const artButton = (zone: string, card: Card) => {
    const id = `${zone}:${card.key}`;
    if (printingsOf(card, cards).length < 2) return null;
    return (
      <button className={`btn ghost small ${arting === id ? "wish-on" : ""}`} aria-expanded={arting === id} title="Choisir l'illustration" aria-label={`Choisir l'illustration de ${card.name}`} onClick={() => setArting(arting === id ? "" : id)}>
        Art
      </button>
    );
  };
  const artPicker = (zone: string, card: Card) =>
    arting === `${zone}:${card.key}` && (
      <div className="art-pick">
        {printingsOf(card, cards).map((c) => (
          <button
            key={c.key}
            className={`tile ${c.key === card.key ? "sel" : ""}`}
            aria-pressed={c.key === card.key}
            title={`${code(c.set, c.number)} · ${c.variant}`}
            onClick={() => (c.key === card.key ? setArting("") : write(withPrinting(deck, card.key, c.key, zone), () => setArting("")))}
          >
            <Thumb card={c} />
            <span className="art-label">
              <span className="num">{code(c.set, c.number)}</span> {c.variant !== "Standard" && c.variant}
            </span>
          </button>
        ))}
      </div>
    );

  // The main deck reads by cost, as a hand is played; the other parts keep the order of the list.
  const lines = deckLines(deck, cards).sort((a, b) => (a.zone === "main" && b.zone === "main" ? (a.card?.energy ?? 99) - (b.card?.energy ?? 99) || a.name.localeCompare(b.name) : 0));
  const legends = [...new Set(cards.filter((c) => c.type === "Legend").map((c) => c.name))].sort((a, b) => a.localeCompare(b));
  // The deck as one picture to share: legend, champion, main deck by cost, battlefields, reserve.
  const picture = async () => {
    setDrawing(true);
    try {
      const part = (zone: string, caption: string) => lines.filter((l) => l.zone === zone && l.card).map((l) => ({ card: l.card!, price: null, tag: `×${l.qty}`, caption: caption || l.name }));
      const items = [...(legend ? [{ card: legend, price: null, tag: "", caption: "Légende" }] : []), ...part("champion", "Champion"), ...part("main", ""), ...part("battlefield", "Champ de bataille"), ...part("side", "Réserve")];
      const blob = await sheetPng(deck.name, `${legend?.name ?? ""} · ${new Date().toLocaleDateString("fr-FR")}`, items, 8);
      if ((await sharePng(blob, pngName(deck.name))) === "saved") toast("Image enregistrée dans les téléchargements.");
    } catch (e) {
      toast(e instanceof Error ? e.message : "L'image n'a pas pu être créée.");
    } finally {
      setDrawing(false);
    }
  };
  // What the deck lacks goes to the wishlist in one go; a wish already there keeps its alert and its larger quantity.
  const lacking = [...new Map(lines.filter((l) => l.missing > 0 && l.card).map((l) => [l.key, l.missing])).entries()];
  const wantAll = () =>
    wishAll.mutate(lacking, {
      onSuccess: () => toast(`${lacking.length} cartes ajoutées à la wishlist.`),
      onError: fail,
    });
  const total = lines.reduce((n, l) => n + l.qty, 0) + (legend ? 1 : 0);
  const missing = lines.reduce((n, l) => n + l.missing, 0);
  const cost = lines.reduce((n, l) => n + l.cost, 0);
  const edit = editing ?? total === 0;

  return (
    <div className="page">
      <div className="head">
        <h1>
          <Link to="/decks" className="muted">
            Decks
          </Link>{" "}
          /
        </h1>
        <input
          className="input grow"
          style={{ maxWidth: 320, fontWeight: 600 }}
          defaultValue={deck.name}
          key={deck.id}
          onBlur={(e) => e.target.value.trim() && e.target.value.trim() !== deck.name && write({ ...deck, name: e.target.value.trim() })}
          onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
          aria-label="Nom du deck"
        />
        <button className={`btn ${edit ? "primary" : ""}`} onClick={() => setEditing(!edit)}>
          {edit ? "Terminé" : "Modifier"}
        </button>
        <button className="btn" onClick={copy} disabled={total === 0}>
          Copier la liste
        </button>
        <button className="btn" onClick={picture} disabled={total === 0 || drawing} title="Le deck en une image, à partager">
          Image
        </button>
        <button className="btn" onClick={() => setImporting(!importing)}>
          Importer
        </button>
        <button className="btn" disabled={copyDeck.isPending} onClick={() => copyDeck.mutate(deck, { onSuccess: (d) => (toast("Deck dupliqué."), go(`/decks/${d.id}`)), onError: fail })} title="Une copie de ce deck, pour essayer autre chose">
          Dupliquer
        </button>
        {lacking.length > 0 && (
          <button className="btn" onClick={wantAll} disabled={wishAll.isPending} title="Ajoute à la wishlist les cartes qui manquent pour jouer ce deck">
            ☆ Manquantes en wishlist
          </button>
        )}
        {confirming ? (
          <>
            <button className="btn danger" onClick={() => remove.mutate(deck.id, { onSuccess: () => go("/decks") })}>
              Supprimer définitivement
            </button>
            <button className="btn ghost" onClick={() => setConfirming(false)}>
              Garder
            </button>
          </>
        ) : (
          <button className="btn ghost danger" onClick={() => setConfirming(true)}>
            Supprimer
          </button>
        )}
      </div>
      {importing && (
        <ImportBox
          cards={cards}
          action={deck.cards.length > 0 || deck.legend ? "Remplacer le contenu du deck" : "Importer dans ce deck"}
          busy={save.isPending}
          onClose={() => setImporting(false)}
          onImport={(r) => write({ ...deck, legend: r.legend, cards: r.cards }, () => (setImporting(false), toast("Liste importée.")))}
        />
      )}
      <div className="stats">
        <div className="stat">
          <span className="label">Cartes</span>
          <span className="num">{total}</span>
        </div>
        <div className="stat">
          <span className="label">Manquantes</span>
          <span className="num">{missing}</span>
        </div>
        <div className="stat">
          <span className="label">Reste à payer</span>
          <Money cents={cost} />
        </div>
        <div className="grow" />
      </div>
      <div className="deck-tabs">
        <Seg value={view} onChange={setView} options={[["cards", "Cartes"], ["stats", "Statistiques"], ["plans", "Plans de réserve"], ["games", "Parties"], ["versions", "Versions"], ["notes", "Notes"]]} />
      </div>
      {total > 0 && (view === "cards" || view === "stats") && <Legality deck={deck} cards={cards} />}

      {view === "games" ? (
        <Games deckId={deck.id} />
      ) : view === "plans" ? (
        <Plans deck={deck} lines={lines} legends={legends} />
      ) : view === "versions" ? (
        <Versions deck={deck} cards={cards} write={write} />
      ) : view === "notes" ? (
        <Notes deck={deck} lines={lines} write={write} />
      ) : view === "stats" && total > 0 ? (
        <>
          <DeckCharts lines={lines} />
          <HandTool key={deck.id} lines={lines} />
        </>
      ) : edit ? (
        <>
        <div className="only-s" style={{ marginBottom: 12 }}>
          <Seg value={pane} onChange={setPane} options={[["deck", "Le deck"], ["cards", "Ajouter des cartes"]]} />
        </div>

        <div className={`deck-editor show-${pane}`}>
          <section className="deck-browser">
            <div className="row wrap" style={{ marginBottom: 10 }}>
              <input className="input grow" style={{ minWidth: 180 }} placeholder="Chercher : nom, OGN-027, domaine…" value={query} onChange={(e) => setQuery(e.target.value)} type="search" aria-label="Chercher une carte à ajouter" />
              <span className="muted">Ajouter au</span>
              <Seg value={target} onChange={setTarget} options={[["main", "Deck"], ["side", "Réserve"]]} />
            </div>
            <div className="row wrap" style={{ marginBottom: 12, gap: 6 }}>
              {TYPES.map(([value, label]) => (
                <button key={value} className={`btn small ${type === value ? "wish-on" : "ghost"}`} aria-pressed={type === value} onClick={() => setType(value)}>
                  {label}
                </button>
              ))}
              {legend && (
                <label className="row muted" style={{ gap: 6, marginLeft: "auto" }}>
                  <input type="checkbox" checked={inDomains} onChange={(e) => setInDomains(e.target.checked)} />
                  Domaines de la légende <Domains list={legend.domains} />
                </label>
              )}
            </div>
            {found.length === 0 ? (
              <p className="empty">Aucune carte ne correspond.</p>
            ) : (
              <div className="binder" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(112px, 1fr))" }}>
                {found.slice(0, BROWSE).map((c) => {
                  const n = c.type === "Legend" ? Number(deck.legend === c.key) : deck.cards.filter((x) => byKey.get(x.key)?.name === c.name).reduce((k, x) => k + x.qty, 0);
                  return (
                    <div key={c.key} className="tile" onClick={() => pick(c)} role="button" tabIndex={0} onKeyDown={(e) => e.key === "Enter" && pick(c)} title={`Ajouter ${c.name}`}>
                      <Thumb card={c} />
                      {n > 0 && <span className="copies num">{n}</span>}
                      <button
                        className="plus"
                        style={{ opacity: 1 }}
                        aria-label={`Voir la fiche de ${c.name}`}
                        onClick={(e) => {
                          e.stopPropagation();
                          select(c.key);
                        }}
                      >
                        i
                      </button>
                    </div>
                  );
                })}
              </div>
            )}
            {found.length > BROWSE && <p className="muted" style={{ marginTop: 10 }}>{found.length - BROWSE} autres cartes : précise la recherche ou choisis un type.</p>}
          </section>

          <aside className="deck-list block">
            <div className="deck-zone">
              <h2>
                Légende <span className={`num ${legend ? "full" : "muted"}`}>{legend ? 1 : 0}/1</span>
              </h2>
              {legend ? (
                <div className="deck-row" style={{ gridTemplateColumns: "minmax(0, 1fr) auto auto auto" }}>
                  <button className="name" onClick={() => select(legend.key)}>
                    {legend.name}
                  </button>
                  <Domains list={legend.domains} />
                  <span>{artButton("legend", legend)}</span>
                  <button className="btn ghost small" onClick={() => write({ ...deck, legend: "" })} aria-label="Retirer la légende">
                    ✕
                  </button>
                </div>
              ) : (
                <p className="faint">Choisis une légende dans les cartes (filtre « Légendes »).</p>
              )}
              {legend && artPicker("legend", legend)}
            </div>
            {ZONES.map(([zone, label, goal]) => {
              const rows = lines.filter((l) => l.zone === zone);
              const n = rows.reduce((k, l) => k + l.qty, 0);
              return (
                <div key={zone} className="deck-zone">
                  <h2>
                    {label} <span className={`num ${n === goal ? "full" : n > goal ? "over" : "muted"}`}>{n}/{goal}</span>
                  </h2>
                  {rows.length === 0 && zone === "champion" && <p className="faint">Touche ★ sur un champion du deck principal.</p>}
                  {rows.map((l) => (
                    <Fragment key={l.key + l.zone}>
                    <div className="deck-row">
                      <Counter value={l.qty} busy={save.isPending} onAdd={() => bump(l.key, zone, 1)} onRemove={() => bump(l.key, zone, -1)} />
                      <button className="name" onClick={() => l.card && select(l.key)}>
                        {l.card?.energy != null && <span className="num cost">{l.card.energy}</span>}
                        {l.name}
                      </button>
                      <span className="row" style={{ gap: 2 }}>
                        {l.card && artButton(zone, l.card)}
                        {zone === "main" && l.card?.supertype === "Champion" && (
                          <button className="btn ghost small" title="En faire le champion choisi" aria-label={`Faire de ${l.name} le champion choisi`} onClick={() => crown(l.key)}>
                            ★
                          </button>
                        )}
                      </span>
                      <span className={`num ${l.missing > 0 ? "lack" : "muted"}`} title={l.missing > 0 ? `Il en manque ${l.missing}` : "Possédées"}>
                        {Math.min(l.owned, l.qty)}/{l.qty}
                      </span>
                    </div>
                    {l.card && artPicker(zone, l.card)}
                    </Fragment>
                  ))}
                </div>
              );
            })}
          </aside>
        </div>
        </>
      ) : (
        <div style={{ marginBottom: 22 }}>
          {[["legend", "Légende", 1] as const, ...ZONES].map(([zone, label, goal]) => {
            const rows = zone === "legend" ? (legend ? [{ key: legend.key, card: legend, qty: 1, missing: Number(legend.finishes.every((f) => Object.values(f.own).every((n) => !n))), name: legend.name }] : []) : lines.filter((l) => l.zone === zone);
            if (rows.length === 0) return null;
            const n = rows.reduce((k, l) => k + l.qty, 0);
            return (
              <section key={zone} style={{ marginBottom: 20 }}>
                <h2 style={{ marginBottom: 8 }}>
                  {label} · <span className={`num ${n === goal ? "" : "muted"}`}>{n}/{goal}</span>
                </h2>
                <div className="binder" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(112px, 1fr))" }}>
                  {rows.map((l) =>
                    l.card ? (
                      <div key={l.key} className="tile" onClick={() => select(l.key)} role="button" tabIndex={0} onKeyDown={(e) => e.key === "Enter" && select(l.key)}>
                        <Thumb card={l.card} />
                        <span className="copies num">×{l.qty}</span>
                        <div className="foot">
                          <span className="ellipsis" title={deck.cardNotes?.[l.name]}>
                            {deck.cardNotes?.[l.name] && <span className="noted">✎ </span>}
                            {l.name}
                          </span>
                          {l.missing > 0 && <span className="lack" style={{ whiteSpace: "nowrap" }} title={`Il t'en manque ${l.missing} pour jouer ce deck`}>manque <span className="num">{l.missing}</span></span>}
                        </div>
                      </div>
                    ) : null,
                  )}
                </div>
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}

const DOMAIN_FR: Record<string, string> = { Fury: "Fureur", Calm: "Calme", Mind: "Esprit", Body: "Corps", Chaos: "Chaos", Order: "Ordre", Colorless: "Sans domaine" };
const domainName = (d: string) => d.split("+").map((x) => DOMAIN_FR[x] ?? x).join(" + ");
/** The colour of a domain; a card of two domains is cut in two. */
const domainFill = (d: string) => {
  const [a, b] = d.split("+").map((x) => (x === "Colorless" ? "var(--faint)" : `var(--${x.toLowerCase()})`));
  return b ? `linear-gradient(135deg, ${a} 50%, ${b} 50%)` : a;
};
const TYPE_FR: Record<string, string> = { Unit: "Unités", Spell: "Sorts", Gear: "Équipements", Other: "Autres", Autre: "Autres" };

/** Energy curve of the main deck, in the colours of its domains, with its types and domains. */
function DeckCharts({ lines }: { lines: DeckLine[] }) {
  const s = deckStats(lines);
  if (s.cards === 0) return null;
  const top = Math.max(1, ...s.curve.map((b) => b.qty));
  const most = Math.max(1, ...s.types.map(([, n]) => n));
  return (
    <div className="grid2" style={{ marginBottom: 20 }}>
      <section className="block">
        <h2>
          Courbe d'énergie
          <span className="muted" style={{ fontWeight: 400 }}>
            deck principal{s.average !== null && <> · coût moyen <span className="num">{s.average.toFixed(1).replace(".", ",")}</span></>}
          </span>
        </h2>
        <div className="curve" role="img" aria-label={`Cartes par coût en énergie : ${s.curve.map((b) => `${b.label} : ${b.qty}`).join(", ")}`}>
          {s.curve.map((b) => (
            <div key={b.label} className="curve-step">
              <span className="num">{b.qty || ""}</span>
              <div className="curve-bar" style={{ height: `${(b.qty / top) * 100}%` }}>
                {b.parts.map(([d, n]) => (
                  <i key={d} style={{ flexGrow: n, background: domainFill(d) }} title={`${domainName(d)} : ${n}`} />
                ))}
              </div>
              <span className="num muted">{b.label}</span>
            </div>
          ))}
        </div>
        <div className="legend">
          {s.domains.map(([d, n]) => (
            <span key={d}>
              <i style={{ background: domainFill(d) }} /> {domainName(d)} <span className="num muted">{n}</span>
            </span>
          ))}
        </div>
      </section>
      <section className="block">
        <h2>Types</h2>
        <div className="bars">
          {s.types.map(([type, n]) => (
            <div key={type} className="bar-row">
              <span>{TYPE_FR[type] ?? type}</span>
              <i>
                <b style={{ width: `${(n / most) * 100}%` }} />
              </i>
              <span className="num">{n}</span>
            </div>
          ))}
        </div>
        <h2>Domaines</h2>
        <div style={{ padding: 14 }}>
          <div className="share" role="img" aria-label={s.domains.map(([d, n]) => `${domainName(d)} : ${n}`).join(", ")}>
            {s.domains.map(([d, n]) => (
              <i key={d} style={{ flexGrow: n, background: domainFill(d) }} title={`${domainName(d)} : ${n}`} />
            ))}
          </div>
        </div>
      </section>
    </div>
  );
}

const FAMILY_FR: Record<string, string> = {
  cheap: "Une carte à 2 d'énergie ou moins",
  Unit: "Une unité",
  Spell: "Un sort",
  Gear: "Un équipement",
  champion: "Un champion (en plus du champion choisi)",
};

/** A chance as a figure over a faint bar of the same length. */
function Chance({ p }: { p: number }) {
  const pc = Math.round(p * 100);
  return (
    <td className="chance-cell">
      <div className={`chance ${pc >= 75 ? "high" : pc >= 40 ? "mid" : "low"}`}>
        <span className="num">{pc} %</span>
        <i>
          <b style={{ width: `${pc}%` }} />
        </i>
      </div>
    </td>
  );
}

/** The chances of opening on a family of cards, then on one given card, by number of copies played. */
function OddsTable({ lines }: { lines: DeckLine[] }) {
  const o = odds(lines);
  const rows = (list: typeof o.families, label: (r: (typeof o.families)[number]) => string, detail: boolean) =>
    list.map((r) => (
      <tr key={r.id}>
        <td className="mv-name">
          <div>{label(r)}</div>
          {detail && <div className="muted" style={{ fontSize: 12, whiteSpace: "normal" }}>{r.names.join(", ")}</div>}
        </td>
        <td className="right num">{r.copies}</td>
        {r.chances.map((p, i) => (
          <Chance key={i} p={p} />
        ))}
      </tr>
    ));
  return (
    <>
      <table className="table">
        <thead>
          <tr>
            <th>Avoir au moins…</th>
            <th className="right">Ex.</th>
            <th className="right">Main de {o.seen[0]}</th>
            <th className="right">Après mulligan</th>
            <th className="right">3 pioches plus tard</th>
          </tr>
        </thead>
        <tbody>
          {rows(o.families, (r) => FAMILY_FR[r.id] ?? r.id, false)}
          {rows(o.byCopies, (r) => `Une carte précise jouée en ${r.copies} exemplaire${r.copies > 1 ? "s" : ""}`, true)}
        </tbody>
      </table>
      <p className="muted" style={{ margin: 0, padding: "10px 14px", fontSize: 12 }}>
        Sur les <span className="num">{o.size}</span> cartes du deck principal. « Après mulligan » : en remplaçant {MULLIGAN} cartes pour la chercher, soit <span className="num">{o.seen[1]}</span> cartes vues ; « 3 pioches plus tard » : <span className="num">{o.seen[2]}</span> cartes vues.
      </p>
    </>
  );
}

/** Draw an opening hand again and again, and read the odds of opening on each card. */
function HandTool({ lines }: { lines: DeckLine[] }) {
  const { select } = useShell();
  const cards = mainDeck(lines);
  const byKey = new Map(lines.flatMap((l) => (l.card ? [[l.key, l.card] as const] : [])));
  const [deck, setDeck] = useState<string[] | null>(null);
  const [drawn, setDrawn] = useState(HAND);
  const [aside, setAside] = useState<number[]>([]);
  const [kept, setKept] = useState(false); // the mulligan is over: taken, or passed by drawing
  if (cards.length < HAND) return null;

  const deal = () => {
    setDeck(shuffled(cards));
    setDrawn(HAND);
    setAside([]);
    setKept(false);
  };
  const toggle = (i: number) => setAside(aside.includes(i) ? aside.filter((x) => x !== i) : aside.length < MULLIGAN ? [...aside, i] : aside);

  return (
    <section className="block">
      <h2>
        <span className="grow">
          Main de départ
          <span className="muted" style={{ fontWeight: 400, marginLeft: 8 }}>
            {HAND} cartes sur les <span className="num">{cards.length}</span> du deck principal
          </span>
        </span>
        <button className={`btn small ${deck ? "" : "primary"}`} onClick={deal}>
          {deck ? "Nouvelle main" : "Tirer une main"}
        </button>
      </h2>
      {deck && (
        <div style={{ padding: 14 }}>
          <div className="hand">
            {deck.slice(0, drawn).map((key, i) => {
              const c = byKey.get(key);
              const out = aside.includes(i);
              return (
                <div key={i} className={`tile ${out ? "aside" : ""}`} role="button" tabIndex={0} onClick={() => (kept || !c ? c && select(c.key) : toggle(i))}>
                  {c ? <Thumb card={c} /> : <div className="noart">{key}</div>}
                  {out && <span className="copies">à remplacer</span>}
                  {i >= HAND && <span className="copies num">+{i - HAND + 1}</span>}
                </div>
              );
            })}
          </div>
          <div className="row wrap" style={{ marginTop: 12 }}>
            {!kept && (
              <button
                className="btn"
                disabled={aside.length === 0}
                onClick={() => {
                  setDeck(mulligan(deck, HAND, aside));
                  setAside([]);
                  setKept(true);
                }}
              >
                {aside.length === 0 ? `Touche jusqu'à ${MULLIGAN} cartes à remplacer` : `Remplacer ${aside.length} carte${aside.length > 1 ? "s" : ""}`}
              </button>
            )}
            <button
              className="btn"
              disabled={drawn >= deck.length}
              onClick={() => {
                setDrawn(drawn + 1);
                setAside([]);
                setKept(true);
              }}
            >
              Piocher une carte
            </button>
          </div>
        </div>
      )}
      <details open>
        <summary style={{ cursor: "pointer" }}>
          <h2 style={{ padding: "10px 14px" }}>Chances d'ouvrir sur…</h2>
        </summary>
        <OddsTable lines={lines} />
      </details>
    </section>
  );
}
