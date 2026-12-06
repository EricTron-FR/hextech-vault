import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useHistory, useMovements, useProducts, useSets, useSummary, type Extreme, type Mover } from "../api";
import { CHART_COLORS, LineChart } from "../charts";
import { code, money, pct, reading, shortDay, signed, trend } from "../format";
import { Delta, Loading, Money, Seg, Thumb, useShell } from "../ui";
import { HighNotices, PriceNotices } from "../notices";
import { breakdown, topOwned, type Split } from "../picks";
import { useCards } from "../data";
import { Unpriced } from "../unpriced";
import { SetsTable } from "./Sets";

export function StatLine() {
  const s = useSummary().data;
  if (!s) return <div className="stats"><span className="muted">Chargement…</span></div>;
  const win = (label: string, cents: number, ratio: number) => (
    <div className="stat">
      <span className="label">{label}</span>
      <span className={`num ${trend(cents)}`}>
        {signed(cents)} {ratio !== 0 && <>({pct(ratio)})</>}
      </span>
    </div>
  );
  return (
    <div className="stats">
      <div className="stat">
        <span className="label">Valeur</span>
        <span className="num" style={{ fontSize: 16 }}>
          {money(s.totalCents)}
        </span>
      </div>
      {win("Jour (marché)", s.market1, s.pct1)}
      {win("7 j", s.market7, s.pct7)}
      {win("30 j", s.market30, s.pct30)}
      <div className="stat">
        <span className="label">Exemplaires</span>
        <span className="num">{s.count}</span>
      </div>
      <div className="stat">
        <span className="label">Dernier relevé</span>
        <span className="num">{reading(s.priceDay)}</span>
      </div>
    </div>
  );
}

/** The banner of the home page: what the collection is worth, on the art of its dearest cards. */
function Hero() {
  const s = useSummary().data;
  const { cards } = useCards();
  const { select } = useShell();
  const top = useMemo(() => topOwned(cards, 5), [cards]);
  const [hot, setHot] = useState<number | null>(null); // the card of the fan under the pointer
  if (!s) return null;
  // The dearest card sits in the middle of the fan, the others around it.
  const fan = [3, 1, 0, 2, 4].map((i) => top[i]).filter(Boolean);
  const back = top[0]?.card.img || top[0]?.card.thumb;
  const chip = (label: string, cents: number, ratio: number) => (
    <span className={`chip ${trend(cents)}`}>
      <span className="chip-label">{label}</span>
      <span className="num">
        {signed(cents)}
        {ratio !== 0 && <> ({pct(ratio)})</>}
      </span>
    </span>
  );
  return (
    <section className="hero">
      {back && <img className="hero-back" src={back} alt="" aria-hidden />}
      <div className="hero-text">
        <h1>Ma collection</h1>
        <div className="hero-value num">{money(s.totalCents)}</div>
        <div className="hero-chips">
          {chip("Aujourd'hui", s.market1, s.pct1)}
          {chip("7 jours", s.market7, s.pct7)}
          {chip("30 jours", s.market30, s.pct30)}
        </div>
        <div className="hero-meta">
          <span className="num">{s.count}</span> exemplaires, cotes du <span className="num">{reading(s.priceDay)}</span>
        </div>
      </div>
      {fan.length > 0 && (
        <div className="fan-wrap">
          <div className={`fan n${fan.length}`}>
            {fan.map((t, i) => (
              <button
                key={t.card.key + t.finish}
                className={`fan-card ${t.finish === "foil" ? "foil" : ""} ${hot === i ? "hot" : ""}`}
                onClick={() => select(t.card.key)}
                onMouseEnter={() => setHot(i)}
                onMouseLeave={() => setHot(null)}
                onFocus={() => setHot(i)}
                onBlur={() => setHot(null)}
                aria-label={`${t.card.name}, ${money(t.price)}`}
              >
                <Thumb card={t.card} />
              </button>
            ))}
          </div>
          {/* The prices sit under the fan, one per card, where no card covers them. */}
          <div className="fan-prices">
            {fan.map((t, i) => (
              <button key={t.card.key + t.finish} className={`fan-price num ${hot === i ? "hot" : ""}`} onClick={() => select(t.card.key)} onMouseEnter={() => setHot(i)} onMouseLeave={() => setHot(null)} tabIndex={-1} title={t.card.name}>
                {money(t.price)}
              </button>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}

const Mini = ({ card }: { card: ReturnType<typeof useCards>["cards"][number] | undefined }) => (card ? <Thumb card={card} className="mini" /> : <span className="mini" />);

export function Movers({ title, list }: { title: string; list: Mover[] }) {
  const { select } = useShell();
  const { cards } = useCards();
  const byKey = useMemo(() => new Map(cards.map((c) => [c.key, c])), [cards]);
  // What one copy won or lost, whatever the number owned; the largest move first.
  const moved = useMemo(() => [...list].sort((a, b) => Math.abs(b.price - b.prev) - Math.abs(a.price - a.prev)), [list]);
  return (
    <section className="block">
      <h2>{title}</h2>
      {list.length === 0 ? (
        <div className="empty">Rien à signaler entre les deux derniers relevés.</div>
      ) : (
        <table className="table">
          <tbody>
            {moved.map((m) => (
              <tr key={m.key + m.finish} className="click" onClick={() => select(m.key)}>
                <td className="mini-cell">
                  <Mini card={byKey.get(m.key)} />
                </td>
                <td className="num hide-s">{code(m.set, m.number)}</td>
                <td className="mv-name">
                  <div className="row" style={{ gap: 6 }}>
                    <span className="ellipsis">{m.name}</span>
                    {m.finish === "foil" && <span className="tag foil">foil</span>}
                  </div>
                </td>
                <td className="num right muted hide-s">×{m.qty}</td>
                <td className="num right muted">
                  <span className="hide-s">{money(m.prev)} → </span>
                  {money(m.price)}
                </td>
                <td className="right">
                  <Delta cents={m.price - m.prev} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

/** Where the value sits: by set, rarity, domain or finish. */
function Breakdown() {
  const { cards } = useCards();
  const [by, setBy] = useState<Split>("set");
  const parts = useMemo(() => breakdown(cards, by), [cards, by]);
  const total = parts.reduce((n, p) => n + p.cents, 0);
  if (total === 0) return null;
  const most = Math.max(...parts.map((p) => p.cents));
  return (
    <section className="block">
      <h2>
        <span className="grow">Répartition de la valeur</span>
        <Seg value={by} onChange={setBy} options={[["set", "Set"], ["rarity", "Rareté"], ["domain", "Domaine"], ["finish", "Finition"]]} />
      </h2>
      <div className="bars">
        {parts.map((p) => (
          <div key={p.label} className="bar-row wide">
            <span className="ellipsis">{p.label}</span>
            <i>
              <b style={{ width: `${(p.cents / most) * 100}%` }} />
            </i>
            <span className="num">{money(p.cents)}</span>
            <span className="num muted">{Math.round((p.cents / total) * 100)} %</span>
          </div>
        ))}
      </div>
      {by === "domain" && <p className="muted" style={{ margin: "0 14px 12px", fontSize: 12 }}>Une carte à deux domaines compte pour moitié dans chacun.</p>}
    </section>
  );
}

/** The dearest cards held, by the price of one copy. */
/** The sealed products held or once held; nothing shown when there is none. */
function Boxes() {
  const mine = (useProducts().data ?? []).filter((p) => p.holdings.length > 0);
  if (mine.length === 0) return null;
  const count = (p: (typeof mine)[number], state: "sealed" | "opened") => p.holdings.filter((h) => h.state === state).length;
  const sealedValue = mine.reduce((n, p) => n + count(p, "sealed") * (p.priceCents ?? 0), 0);
  return (
    <section className="block" style={{ marginBottom: 16 }}>
      <h2>
        <span className="grow">Mes coffrets</span>
        <Link to="/coffrets" className="muted">
          coffrets →
        </Link>
      </h2>
      <div className="boxes">
        {mine.map((p) => {
          const sealed = count(p, "sealed");
          const opened = count(p, "opened");
          return (
            <Link key={p.id} to="/coffrets" className={`box ${sealed === 0 ? "opened" : ""}`}>
              <span className="box-name">{p.name}</span>
              <span className="box-state muted">{[sealed ? `${sealed} scellé${sealed > 1 ? "s" : ""}` : "", opened ? `${opened} ouvert${opened > 1 ? "s" : ""}` : ""].filter(Boolean).join(", ")}</span>
              <span className="box-price">{sealed > 0 ? <Money cents={p.priceCents === null ? null : sealed * p.priceCents} /> : <span className="num faint">cote <Money cents={p.priceCents} /></span>}</span>
            </Link>
          );
        })}
      </div>
      {sealedValue > 0 && (
        <p className="muted" style={{ margin: 0, padding: "0 14px 12px", fontSize: 12 }}>
          Scellés : <Money cents={sealedValue} /> à la cote du jour.
        </p>
      )}
    </section>
  );
}

function TopCards() {
  const { cards } = useCards();
  const { select } = useShell();
  const top = useMemo(() => topOwned(cards, 10), [cards]);
  if (top.length === 0) return null;
  return (
    <section className="block">
      <h2>
        <span className="grow">Mes cartes les plus chères</span>
        <Link to="/collection" className="muted">
          collection →
        </Link>
      </h2>
      <table className="table">
        <tbody>
          {top.map((t, i) => (
            <tr key={t.card.key + t.finish} className="click" onClick={() => select(t.card.key)}>
              <td className="num faint" style={{ width: 28 }}>
                {i + 1}
              </td>
              <td className="mini-cell">
                <Mini card={t.card} />
              </td>
              <td className="num hide-s">{code(t.card.set, t.card.number)}</td>
              <td className="mv-name">
                <div className="row" style={{ gap: 6 }}>
                  <span className="ellipsis">{t.card.name}</span>
                  {t.finish === "foil" && <span className="tag foil">foil</span>}
                </div>
              </td>
              <td className="num right muted">{t.qty > 1 ? `×${t.qty}` : ""}</td>
              <td className="right">
                <Money cents={t.price} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

export function Extremes({ title, list }: { title: string; list: Extreme[] }) {
  const { select } = useShell();
  return (
    <section className="block">
      <h2>{title}</h2>
      {list.length === 0 ? (
        <div className="empty">Aucun pour l'instant. Il faut au moins cinq relevés par carte.</div>
      ) : (
        <table className="table">
          <tbody>
            {list.map((m) => (
              <tr key={m.key + m.finish} className="click" onClick={() => select(m.key)}>
                <td className="num">{code(m.set, m.number)}</td>
                <td className="ellipsis" style={{ maxWidth: 200 }}>
                  {m.name} {m.finish === "foil" && <span className="tag foil">foil</span>}
                </td>
                <td className="num right muted">{shortDay(m.day)}</td>
                <td className="right">
                  <Money cents={m.price} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

export function Dashboard() {
  const summary = useSummary();
  const history = useHistory("all");
  const moves = useMovements(12);
  const sets = useSets();
  const { select, openQuick } = useShell();
  const { cards } = useCards();
  const byKey = useMemo(() => new Map(cards.map((c) => [c.key, c])), [cards]);
  const line = useMemo(
    () => [{ name: "Valeur", color: CHART_COLORS[0], points: (history.data ?? []).slice(-30).map((p) => ({ day: p.day, value: p.owned / 100 })) }],
    [history.data],
  );
  if (!summary.data) return <div className="page"><Loading error={summary.error} /></div>;
  const s = summary.data;
  const empty = s.count === 0;
  const recent = (moves.data ?? []).filter((m) => !m.reverses);

  return (
    <div className="page">
      <Hero />
      <PriceNotices />
      <HighNotices />
      {empty ? (
        <p className="empty">
          La collection est vide. Ouvre un <Link to="/sets" style={{ color: "var(--accent)" }}>set</Link> pour le remplir, ou lance la{" "}
          <button className="btn small" onClick={openQuick}>
            saisie rapide
          </button>
          .
        </p>
      ) : line[0].points.length === 0 ? null : (
        <section className="block" style={{ marginBottom: 16 }}>
          <h2>
            <span className="grow">Valeur sur 30 jours</span>
            <Link to="/cours" className="muted">
              cours →
            </Link>
          </h2>
          <div style={{ padding: "10px 6px 4px" }}>
            <LineChart lines={line} />
          </div>
        </section>
      )}
      {recent.length > 0 && (
        <section className="block" style={{ marginBottom: 16 }}>
          <h2>
            <span className="grow">Derniers ajouts</span>
            <Link to="/journal" className="muted">
              journal →
            </Link>
          </h2>
          <div className="strip">
            {recent.map((m) => {
              const card = byKey.get(m.key);
              return (
                <button key={m.id} className={`strip-card ${m.undone ? "dim" : ""}`} onClick={() => select(m.key)} title={m.name}>
                  {card ? <Thumb card={card} /> : <span className="noart">{m.name}</span>}
                  <span className={`strip-qty num ${m.qty < 0 ? "out" : ""}`}>{m.qty > 0 ? `+${m.qty}` : m.qty}</span>
                  <span className="strip-foot">
                    <span className="num muted">{shortDay(m.day)}</span>
                    <Money cents={m.priceCents} />
                  </span>
                </button>
              );
            })}
          </div>
        </section>
      )}
      <Boxes />
      <div className="grid2">
        <Movers title="Hausses du jour" list={s.up} />
        <Movers title="Baisses du jour" list={s.down} />
        <TopCards />
        <Breakdown />
        <section className="block">
          <h2>
            <span className="grow">Sets suivis</span>
            <Link to="/sets" className="muted">
              tous →
            </Link>
          </h2>
          <SetsTable sets={(sets.data ?? []).filter((x) => !x.hidden && x.baseSize)} compact />
        </section>
      </div>
      <Unpriced />
    </div>
  );
}
