// What a deck lives through beyond its list: is it legal, its notes, its versions, its plans for
// the reserve, the matches played with it.
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { ApiError, api, useBans, useDecks, useGames, usePlans, useVersions, useWrite, type Card, type Deck, type DeckPlan, type Game, type Swap } from "../api";
import { useCards } from "../data";
import { diffLists, legality, record, sharedCards, type Tally } from "../deckcheck";
import type { DeckLine } from "../derive";
import { reading, shortDay } from "../format";
import { Loading, Seg, useShell } from "../ui";

const fail = (toast: (m: string) => void) => (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");

/** Would a tournament take this deck? Says so, or says what is in the way. */
export function Legality({ deck, cards }: { deck: Deck; cards: Card[] }) {
  const bans = useBans();
  const issues = useMemo(() => legality(deck, cards, bans.data ?? {}), [deck, cards, bans.data]);
  if (issues.length === 0)
    return (
      <p className="legal ok">
        <b>Deck légal en tournoi.</b> <span className="muted">40 cartes, 12 runes, 3 champs de bataille, domaines et cartes bannies vérifiés.</span>
      </p>
    );
  return (
    <div className="legal ko">
      <b>Pas encore légal en tournoi</b>
      <ul>
        {issues.map((i) => (
          <li key={i.code}>
            {i.text}
            {i.names && <span className="names"> {i.names.join(" · ")}</span>}
            {i.code === "banned" && i.names?.map((n) => bans.data?.[n]?.reason && <span key={n} className="muted why">{n} : {bans.data[n].reason}</span>)}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Free notes: the game plan of the deck, and a word on any of its cards. */
export function Notes({ deck, lines, write }: { deck: Deck; lines: DeckLine[]; write: (d: Deck) => void }) {
  const names = [...new Set(lines.filter((l) => l.zone !== "runes").map((l) => l.name))].sort((a, b) => a.localeCompare(b));
  const notes = deck.cardNotes ?? {};
  return (
    <div className="life">
      <section className="block">
        <h2>Plan de jeu</h2>
        <textarea
          className="input"
          rows={7}
          defaultValue={deck.notes ?? ""}
          key={deck.id}
          placeholder="Comment le deck gagne, quoi garder en main de départ, les pièges à éviter…"
          aria-label="Notes du deck"
          onBlur={(e) => e.target.value.trim() !== (deck.notes ?? "") && write({ ...deck, notes: e.target.value })}
        />
      </section>
      <section className="block">
        <h2>Un mot par carte</h2>
        {names.length === 0 && <p className="faint">Le deck est vide.</p>}
        {names.map((name) => (
          <label key={name} className="note-row">
            <span className="ellipsis">{name}</span>
            <input
              className="input"
              defaultValue={notes[name] ?? ""}
              placeholder="—"
              aria-label={`Note sur ${name}`}
              onBlur={(e) => e.target.value.trim() !== (notes[name] ?? "") && write({ ...deck, cardNotes: { ...notes, [name]: e.target.value.trim() } })}
              onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
            />
          </label>
        ))}
      </section>
    </div>
  );
}

const PART: Record<string, string> = { main: "Deck principal", side: "Réserve", runes: "Runes", battlefield: "Champs de bataille" };

function Changes({ list }: { list: ReturnType<typeof diffLists> }) {
  if (list.length === 0) return <p className="faint">Même liste qu'aujourd'hui.</p>;
  return (
    <ul className="changes">
      {list.map((c) => (
        <li key={c.part + c.name} className={c.delta > 0 ? "in" : "out"}>
          <span className="num">{c.delta > 0 ? `+${c.delta}` : c.delta}</span> {c.name}
          {c.part !== "main" && <span className="muted"> · {PART[c.part]}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Lists set aside: what changed since each one, and the way back. */
export function Versions({ deck, cards, write }: { deck: Deck; cards: Card[]; write: (d: Deck, then?: () => void) => void }) {
  const versions = useVersions();
  const { toast } = useShell();
  const keep = useWrite((label: string) => api.keepVersion(deck.id, label));
  const drop = useWrite(api.dropVersion);
  const [label, setLabel] = useState("");
  const [back, setBack] = useState(0);
  if (!versions.data) return <Loading error={versions.error} />;
  const mine = versions.data.filter((v) => v.deckId === deck.id);
  return (
    <div className="life">
      <section className="block">
        <h2>Mettre la liste de côté</h2>
        <p className="muted">Avant de changer des cartes, garde la liste telle qu'elle est : tu verras ensuite ce qui a bougé, et tu pourras y revenir.</p>
        <div className="row wrap">
          <input className="input grow" value={label} onChange={(e) => setLabel(e.target.value)} placeholder="Un nom : « avant le tournoi », « v2 sans Falling Star »…" aria-label="Nom de la version" />
          <button className="btn primary" disabled={keep.isPending} onClick={() => keep.mutate(label, { onSuccess: () => (setLabel(""), toast("Version gardée.")), onError: fail(toast) })}>
            Garder cette version
          </button>
        </div>
      </section>
      {mine.length === 0 ? (
        <p className="empty">Aucune version gardée.</p>
      ) : (
        mine.map((v) => (
          <section key={v.id} className="block">
            <div className="row wrap">
              <h2 className="grow version-name">
                {v.label || "Sans nom"} <span className="muted num">{reading(v.savedAt)}</span>
              </h2>
              {back === v.id ? (
                <>
                  <button className="btn primary" onClick={() => write({ ...deck, legend: v.legend, cards: v.cards }, () => (setBack(0), toast("Deck revenu à cette version.")))}>
                    Oui, revenir à cette liste
                  </button>
                  <button className="btn ghost" onClick={() => setBack(0)}>
                    Annuler
                  </button>
                </>
              ) : (
                <button className="btn" onClick={() => setBack(v.id)}>
                  Revenir à cette version
                </button>
              )}
              <button className="btn ghost danger" onClick={() => drop.mutate(v.id, { onError: fail(toast) })} aria-label="Supprimer cette version">
                ✕
              </button>
            </div>
            <p className="muted">Depuis cette version :</p>
            <Changes list={diffLists(v.cards, deck.cards, cards)} />
          </section>
        ))
      )}
    </div>
  );
}

function SwapList({ title, pool, value, onChange }: { title: string; pool: { name: string; max: number }[]; value: Swap[]; onChange: (s: Swap[]) => void }) {
  const qty = (name: string) => value.find((s) => s.name === name)?.qty ?? 0;
  const set = (name: string, n: number) => onChange([...value.filter((s) => s.name !== name), ...(n > 0 ? [{ name, qty: n }] : [])].sort((a, b) => a.name.localeCompare(b.name)));
  const total = value.reduce((n, s) => n + s.qty, 0);
  return (
    <div className="swap">
      <h3>
        {title} <span className="num muted">{total}</span>
      </h3>
      {pool.length === 0 && <p className="faint">Rien à proposer.</p>}
      {pool.map((p) => (
        <div key={p.name} className={`swap-row ${qty(p.name) ? "on" : ""}`}>
          <button className="btn ghost small" onClick={() => set(p.name, qty(p.name) - 1)} disabled={!qty(p.name)} aria-label={`Un de moins : ${p.name}`}>
            −
          </button>
          <span className="num">{qty(p.name)}</span>
          <button className="btn ghost small" onClick={() => set(p.name, qty(p.name) + 1)} disabled={qty(p.name) >= p.max} aria-label={`Un de plus : ${p.name}`}>
            +
          </button>
          <span className="ellipsis">{p.name}</span>
          <span className="num muted">/{p.max}</span>
        </div>
      ))}
    </div>
  );
}

/** Against each opponent: what comes in from the reserve, what leaves the main deck. Read between two games. */
export function Plans({ deck, lines, legends }: { deck: Deck; lines: DeckLine[]; legends: string[] }) {
  const plans = usePlans();
  const { toast } = useShell();
  const put = useWrite(api.putPlan);
  const drop = useWrite((o: string) => api.dropPlan(deck.id, o));
  const [open, setOpen] = useState("");
  const [name, setName] = useState("");
  const [draft, setDraft] = useState<DeckPlan | null>(null);
  if (!plans.data) return <Loading error={plans.error} />;
  const mine = plans.data.filter((p) => p.deckId === deck.id);
  const pool = (zones: string[]) => {
    const m = new Map<string, number>();
    for (const l of lines) if (zones.includes(l.zone)) m.set(l.name, (m.get(l.name) ?? 0) + l.qty);
    return [...m].map(([n, max]) => ({ name: n, max })).sort((a, b) => a.name.localeCompare(b.name));
  };
  const start = (opponent: string) => {
    const had = mine.find((p) => p.opponent === opponent);
    setDraft(had ?? { deckId: deck.id, opponent, ins: [], outs: [], note: "" });
    setOpen(opponent);
  };
  const sum = (s: Swap[]) => s.reduce((n, x) => n + x.qty, 0);
  return (
    <div className="life">
      <section className="block">
        <h2>Un plan contre…</h2>
        <div className="row wrap">
          <input className="input grow" list="legends" value={name} onChange={(e) => setName(e.target.value)} placeholder="La légende en face : Kai'Sa, Jinx…" aria-label="Adversaire du plan" onKeyDown={(e) => e.key === "Enter" && name.trim() && (start(name.trim()), setName(""))} />
          <datalist id="legends">
            {legends.map((l) => (
              <option key={l} value={l} />
            ))}
          </datalist>
          <button className="btn primary" disabled={!name.trim()} onClick={() => (start(name.trim()), setName(""))}>
            Préparer
          </button>
        </div>
      </section>
      {open && draft && !mine.some((p) => p.opponent === open) && <PlanEditor draft={draft} setDraft={setDraft} pool={pool} busy={put.isPending} onSave={() => put.mutate(draft, { onSuccess: () => (setOpen(""), toast("Plan enregistré.")), onError: fail(toast) })} onClose={() => setOpen("")} />}
      {mine.length === 0 && !open && <p className="empty">Aucun plan. Prépare ce que tu sors et ce que tu rentres contre chaque deck que tu croises.</p>}
      {mine.map((p) =>
        open === p.opponent && draft ? (
          <PlanEditor key={p.opponent} draft={draft} setDraft={setDraft} pool={pool} busy={put.isPending} onSave={() => put.mutate(draft, { onSuccess: () => (setOpen(""), toast("Plan enregistré.")), onError: fail(toast) })} onClose={() => setOpen("")} />
        ) : (
          <section key={p.opponent} className="block plan">
            <div className="row wrap">
              <h2 className="grow">Contre {p.opponent}</h2>
              <button className="btn" onClick={() => start(p.opponent)}>
                Modifier
              </button>
              <button className="btn ghost danger" onClick={() => drop.mutate(p.opponent, { onError: fail(toast) })} aria-label={`Supprimer le plan contre ${p.opponent}`}>
                ✕
              </button>
            </div>
            <div className="plan-cols">
              <div>
                <h3 className="in">Entre <span className="num">{sum(p.ins)}</span></h3>
                {p.ins.map((s) => (
                  <p key={s.name}>
                    <span className="num">+{s.qty}</span> {s.name}
                  </p>
                ))}
              </div>
              <div>
                <h3 className="out">Sort <span className="num">{sum(p.outs)}</span></h3>
                {p.outs.map((s) => (
                  <p key={s.name}>
                    <span className="num">−{s.qty}</span> {s.name}
                  </p>
                ))}
              </div>
            </div>
            {sum(p.ins) !== sum(p.outs) && <p className="lack">Le compte n'y est pas : {sum(p.ins)} à entrer, {sum(p.outs)} à sortir.</p>}
            {p.note && <p className="plan-note">{p.note}</p>}
          </section>
        ),
      )}
    </div>
  );
}

function PlanEditor({ draft, setDraft, pool, busy, onSave, onClose }: { draft: DeckPlan; setDraft: (p: DeckPlan) => void; pool: (zones: string[]) => { name: string; max: number }[]; busy: boolean; onSave: () => void; onClose: () => void }) {
  return (
    <section className="block plan">
      <h2>Contre {draft.opponent}</h2>
      <div className="plan-cols">
        <SwapList title="Entre, depuis la réserve" pool={pool(["side"])} value={draft.ins} onChange={(ins) => setDraft({ ...draft, ins })} />
        <SwapList title="Sort du deck principal" pool={pool(["main", "champion"])} value={draft.outs} onChange={(outs) => setDraft({ ...draft, outs })} />
      </div>
      <textarea className="input" rows={3} value={draft.note} onChange={(e) => setDraft({ ...draft, note: e.target.value })} placeholder="Pourquoi, et comment jouer la partie…" aria-label="Note du plan" />
      <div className="row">
        <button className="btn primary" disabled={busy} onClick={onSave}>
          Enregistrer le plan
        </button>
        <button className="btn ghost" onClick={onClose}>
          Annuler
        </button>
      </div>
    </section>
  );
}

const pct = (t: Tally) => (t.rate === null ? "—" : `${Math.round(t.rate * 100)} %`);
const score = (t: Tally) => `${t.won}–${t.lost}${t.drawn ? `–${t.drawn}` : ""}`;

function Rate({ label, tally }: { label: string; tally: Tally }) {
  return (
    <div className="stat">
      <span className="label">{label}</span>
      <span className={`num ${tally.rate === null ? "" : tally.rate >= 0.5 ? "up" : "down"}`}>{pct(tally)}</span>
      <span className="muted num">{score(tally)}</span>
    </div>
  );
}

/** Matches played: enter one in a few taps, read the record by opponent. With deckId, those of one deck. */
export function Games({ deckId }: { deckId?: number }) {
  const games = useGames();
  const decks = useDecks();
  const { cards } = useCards();
  const { toast } = useShell();
  const add = useWrite(api.addGame);
  const drop = useWrite(api.dropGame);
  const today = new Date().toLocaleDateString("sv-SE", { timeZone: "Europe/Paris" });
  const [deck, setDeck] = useState<number | 0>(deckId ?? 0);
  const [filter, setFilter] = useState<number | 0>(0);
  const [opponent, setOpponent] = useState("");
  const [wins, setWins] = useState(2);
  const [losses, setLosses] = useState(0);
  const [first, setFirst] = useState<Game["first"]>("");
  const [event, setEvent] = useState("");
  const [note, setNote] = useState("");
  const [day, setDay] = useState(today);
  const legends = useMemo(() => [...new Set(cards.filter((c) => c.type === "Legend").map((c) => c.name))].sort((a, b) => a.localeCompare(b)), [cards]);
  if (!games.data || !decks.data) return <Loading error={games.error ?? decks.error} />;
  const chosen = deckId ?? (deck || decks.data[0]?.id || 0);
  const shownDeck = deckId ?? filter;
  const list = games.data.filter((g) => !shownDeck || g.deckId === shownDeck);
  const r = record(list);
  const submit = () =>
    add.mutate(
      { deckId: chosen, playedOn: day, opponent: opponent.trim(), wins, losses, first, event: event.trim(), note: note.trim() },
      { onSuccess: () => (setOpponent(""), setNote(""), toast("Partie notée.")), onError: fail(toast) },
    );
  return (
    <div className="life">
      <section className="block game-form">
        <h2>Noter une partie</h2>
        {decks.data.length === 0 ? (
          <p className="faint">
            Crée d'abord un <Link to="/decks">deck</Link>.
          </p>
        ) : (
          <>
            <div className="row wrap">
              {deckId === undefined && (
                <select className="input" value={chosen} onChange={(e) => setDeck(Number(e.target.value))} aria-label="Deck joué">
                  {decks.data.map((d) => (
                    <option key={d.id} value={d.id}>
                      {d.name}
                    </option>
                  ))}
                </select>
              )}
              <input className="input grow" list="game-legends" value={opponent} onChange={(e) => setOpponent(e.target.value)} placeholder="Contre : la légende en face" aria-label="Adversaire" />
              <datalist id="game-legends">
                {legends.map((l) => (
                  <option key={l} value={l} />
                ))}
              </datalist>
            </div>
            <div className="row wrap">
              <span className="muted">Score</span>
              <Seg value={`${wins}-${losses}`} onChange={(v) => (setWins(Number(v[0])), setLosses(Number(v[2])))} options={[["2-0", "2–0"], ["2-1", "2–1"], ["1-0", "1–0"], ["1-1", "1–1"], ["0-1", "0–1"], ["1-2", "1–2"], ["0-2", "0–2"]]} />
            </div>
            <div className="row wrap">
              <span className="muted">Qui commence</span>
              <Seg value={first} onChange={setFirst} options={[["me", "Moi"], ["them", "L'adversaire"], ["", "Non noté"]]} />
              <input className="input" type="date" value={day} max={today} onChange={(e) => setDay(e.target.value)} aria-label="Date de la partie" />
            </div>
            <div className="row wrap">
              <input className="input" value={event} onChange={(e) => setEvent(e.target.value)} placeholder="Tournoi, soirée…" aria-label="Événement" style={{ flex: "1 1 160px" }} />
              <input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="Une note" aria-label="Note sur la partie" style={{ flex: "2 1 220px" }} onKeyDown={(e) => e.key === "Enter" && submit()} />
              <button className="btn primary" disabled={add.isPending || !chosen} onClick={submit}>
                Noter
              </button>
            </div>
          </>
        )}
      </section>

      {deckId === undefined && decks.data.length > 1 && games.data.length > 0 && (
        <div className="row wrap">
          <span className="muted">Voir</span>
          <select className="input" value={filter} onChange={(e) => setFilter(Number(e.target.value))} aria-label="Deck affiché">
            <option value={0}>Tous les decks</option>
            {decks.data.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        </div>
      )}

      {list.length === 0 ? (
        <p className="empty">Aucune partie notée. Le bilan par adversaire se dessine dès les premières.</p>
      ) : (
        <>
          <div className="stats">
            <Rate label="Victoires" tally={r.total} />
            <div className="stat">
              <span className="label">Parties</span>
              <span className="num">{r.total.played}</span>
            </div>
            <Rate label="En commençant" tally={r.first.me} />
            <Rate label="En second" tally={r.first.them} />
          </div>
          <section className="block">
            <h2>Par adversaire</h2>
            <table className="table">
              <thead>
                <tr>
                  <th>Contre</th>
                  <th className="right">Parties</th>
                  <th className="right">Bilan</th>
                  <th className="right">Victoires</th>
                  <th style={{ width: "34%" }} />
                </tr>
              </thead>
              <tbody>
                {r.byOpponent.map((o) => (
                  <tr key={o.opponent}>
                    <td>{o.opponent || <span className="faint">Non noté</span>}</td>
                    <td className="right num">{o.played}</td>
                    <td className="right num">{score(o)}</td>
                    <td className={`right num ${o.rate === null ? "" : o.rate >= 0.5 ? "up" : "down"}`}>{pct(o)}</td>
                    <td>{o.rate !== null && <span className="rate-bar"><i style={{ width: `${o.rate * 100}%` }} /></span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
          <section className="block">
            <h2>Parties</h2>
            <table className="table">
              <tbody>
                {list.map((g) => (
                  <tr key={g.id}>
                    <td className="num muted">{shortDay(g.playedOn)}</td>
                    <td className={`num ${g.wins > g.losses ? "up" : g.wins < g.losses ? "down" : ""}`}>
                      {g.wins}–{g.losses}
                    </td>
                    <td>
                      {g.opponent || <span className="faint">Non noté</span>}
                      {deckId === undefined && <span className="muted"> · {g.deckName}</span>}
                    </td>
                    <td className="muted hide-s">{g.first === "me" ? "Je commence" : g.first === "them" ? "Il commence" : ""}</td>
                    <td className="muted hide-s">{[g.event, g.note].filter(Boolean).join(" · ")}</td>
                    <td className="right">
                      <button className="btn ghost small" onClick={() => drop.mutate(g.id, { onError: fail(toast) })} aria-label="Supprimer cette partie">
                        ✕
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </>
      )}
    </div>
  );
}

/** The screen of all matches, every deck together. */
export function GamesPage() {
  return (
    <div className="page">
      <div className="head">
        <h1>Parties</h1>
      </div>
      <Games />
    </div>
  );
}

/** Cards two decks or more ask for and that are not owned in enough copies to build them all at once. */
export function SharedCards({ decks, cards }: { decks: Deck[]; cards: Card[] }) {
  const { select } = useShell();
  const list = useMemo(() => sharedCards(decks, cards), [decks, cards]);
  if (list.length === 0) return null;
  return (
    <section className="block" style={{ marginTop: 28 }}>
      <h2>Cartes que plusieurs decks se disputent</h2>
      <p className="muted">Pour monter ces decks en même temps, il manque des exemplaires.</p>
      <table className="table">
        <thead>
          <tr>
            <th>Carte</th>
            <th className="right">Possédées</th>
            <th className="right">Demandées</th>
            <th className="right">Manque</th>
            <th className="hide-s">Decks</th>
          </tr>
        </thead>
        <tbody>
          {list.map((s) => (
            <tr key={s.name} className="click" onClick={() => select(s.key)}>
              <td>{s.name}</td>
              <td className="right num">{s.owned}</td>
              <td className="right num">{s.needed}</td>
              <td className="right num lack">{s.short}</td>
              <td className="muted hide-s">{s.decks.map((d) => `${d.name} ×${d.qty}`).join(" · ")}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
