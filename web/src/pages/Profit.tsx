import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useProfit, type ProfitLine } from "../api";
import { money, pct, shortDay, signed, trend } from "../format";
import { PaidField } from "../paid";
import { Loading, Money, Seg, useShell } from "../ui";

const GROUPS: [string, string][] = [["booster", "Boosters"], ["achat", "Achats à l'unité"], ["coffret", "Coffrets"], ["échange", "Échanges"]];
const groupOf = (l: ProfitLine) => GROUPS.find(([o]) => o === l.origin)?.[1] ?? "Autres";
const gain = (l: ProfitLine) => (l.valueCents ?? 0) - l.paidCents;

/** What was paid against what it is worth today, over the purchases whose price was entered. */
export function Profit() {
  const profit = useProfit();
  const { select } = useShell();
  const [sort, setSort] = useState<"day" | "gain">("day");
  const p = profit.data;
  const lines = useMemo(() => (sort === "gain" ? [...(p?.lines ?? [])].sort((a, b) => gain(b) - gain(a)) : (p?.lines ?? [])), [p, sort]);
  const groups = useMemo(() => {
    const m = new Map<string, { paid: number; value: number; n: number }>();
    for (const l of p?.lines ?? []) {
      const g = m.get(groupOf(l)) ?? { paid: 0, value: 0, n: 0 };
      g.paid += l.paidCents;
      g.value += l.valueCents ?? 0;
      g.n += 1;
      m.set(groupOf(l), g);
    }
    return [...m.entries()].sort((a, b) => b[1].paid - a[1].paid);
  }, [p]);
  if (!p) return <div className="page"><Loading error={profit.error} /></div>;
  const total = p.valueCents - p.paidCents;

  return (
    <div className="page">
      <div className="head">
        <h1>Gains et pertes</h1>
        {p.lines.length > 0 && <Seg value={sort} onChange={setSort} options={[["day", "Par date"], ["gain", "Par gain"]]} />}
      </div>
      {p.lines.length === 0 ? (
        <p className="empty">
          Rien à comparer pour l'instant : il faut dire ce que tu as payé. Le champ « payé » se trouve dans la fiche d'une carte (avant de l'ajouter), dans l'écran{" "}
          <Link to="/booster" style={{ color: "var(--accent)" }}>Ouvrir un booster</Link>, sur chaque exemplaire d'un <Link to="/coffrets" style={{ color: "var(--accent)" }}>coffret</Link>, et sur chaque ligne du{" "}
          <Link to="/journal" style={{ color: "var(--accent)" }}>journal</Link> pour les achats déjà saisis.
        </p>
      ) : (
        <>
          <div className="stats">
            <div className="stat">
              <span className="label">Payé</span>
              <Money cents={p.paidCents} />
            </div>
            <div className="stat">
              <span className="label">Vaut aujourd'hui</span>
              <Money cents={p.valueCents} />
            </div>
            <div className="stat">
              <span className="label">{total >= 0 ? "Gain" : "Perte"}</span>
              <span className={`num ${trend(total)}`}>
                {signed(total)} {p.paidCents > 0 && <>({pct(total / p.paidCents)})</>}
              </span>
            </div>
          </div>
          <section className="block" style={{ marginBottom: 16 }}>
            <table className="table">
              <thead>
                <tr>
                  <th>Origine</th>
                  <th className="right hide-s">Achats</th>
                  <th className="right">Payé</th>
                  <th className="right">Vaut</th>
                  <th className="right">Écart</th>
                </tr>
              </thead>
              <tbody>
                {groups.map(([name, g]) => (
                  <tr key={name}>
                    <td>{name}</td>
                    <td className="right num hide-s">{g.n}</td>
                    <td className="right num">{money(g.paid)}</td>
                    <td className="right num">{money(g.value)}</td>
                    <td className="right">
                      <span className={`num ${trend(g.value - g.paid)}`}>{signed(g.value - g.paid)}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
          <div className="scroll-x">
            <table className="table">
              <thead>
                <tr>
                  <th className="hide-s">Date</th>
                  <th>Achat</th>
                  <th className="right">Payé</th>
                  <th className="right">Vaut</th>
                  <th className="right">Écart</th>
                </tr>
              </thead>
              <tbody>
                {lines.map((l) => (
                  <tr key={l.kind + l.id} className={l.key ? "click" : ""} onClick={() => l.key && select(l.key)}>
                    <td className="num muted hide-s">{shortDay(l.day)}</td>
                    <td className="mv-name">
                      <div className="ellipsis">
                        {l.qty > 1 && <span className="num">{l.qty} × </span>}
                        {l.name}
                      </div>
                      <div className="muted ellipsis" style={{ fontSize: 11.5 }}>
                        {[l.code, l.detail.replace("normal", "non-foil"), l.origin].filter(Boolean).join(", ")}
                      </div>
                    </td>
                    <td className="right">
                      <PaidField kind={l.kind === "card" ? "movement" : "holding"} id={l.id} cents={l.paidCents} label={`Prix payé pour ${l.name}`} />
                    </td>
                    <td className="right num">{money(l.valueCents)}</td>
                    <td className="right">{l.valueCents === null ? <span className="num faint">—</span> : <span className={`num ${trend(gain(l))}`}>{signed(gain(l))}</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="muted" style={{ fontSize: 12, marginTop: 14, maxWidth: "80ch" }}>
            Ne compte que les achats dont le prix est saisi, à la cote du jour. Un coffret ouvert vaut les cartes qu'il contenait. Une carte achetée puis échangée ou vendue compte encore : retire son prix ici pour l'écarter.
            {p.unpriced > 0 && <> {p.unpriced} achat(s) sans cote aujourd'hui, comptés pour zéro.</>}
          </p>
        </>
      )}
    </div>
  );
}
