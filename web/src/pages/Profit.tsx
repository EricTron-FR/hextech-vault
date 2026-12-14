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
  const realised = p.receivedCents - p.soldCostCents;
  const anySale = p.sales.length > 0;

  return (
    <div className="page">
      <div className="head">
        <h1>Gains et pertes</h1>
        {p.lines.length > 0 && <Seg value={sort} onChange={setSort} options={[["day", "Par date"], ["gain", "Par gain"]]} />}
      </div>
      {p.lines.length === 0 && !anySale ? (
        <p className="empty">
          Rien à comparer pour l'instant : il faut dire ce que tu as payé. Le champ « payé » se trouve dans la fiche d'une carte (avant de l'ajouter), dans l'écran{" "}
          <Link to="/booster" style={{ color: "var(--accent)" }}>Ouvrir un booster</Link>, sur chaque exemplaire d'un <Link to="/coffrets" style={{ color: "var(--accent)" }}>coffret</Link>, et sur chaque ligne du{" "}
          <Link to="/journal" style={{ color: "var(--accent)" }}>journal</Link> pour les achats déjà saisis. Pour une vente, remplis « vendu l'unité » dans la fiche avant de toucher « − », ou le prix d'un retrait dans le journal.
        </p>
      ) : (
        <>
          <div className="stats">
            {anySale && (
              <div className="stat">
                <span className="label">{realised >= 0 ? "Gain réalisé" : "Perte réalisée"}</span>
                <span className={`num ${trend(realised)}`}>
                  {signed(realised)} {p.soldCostCents > 0 && <>({pct(realised / p.soldCostCents)})</>}
                </span>
              </div>
            )}
            <div className="stat">
              <span className="label">Payé, encore chez toi</span>
              <Money cents={p.paidCents} />
            </div>
            <div className="stat">
              <span className="label">Vaut aujourd'hui</span>
              <Money cents={p.valueCents} />
            </div>
            <div className="stat">
              <span className="label">{total >= 0 ? "Gain latent" : "Perte latente"}</span>
              <span className={`num ${trend(total)}`}>
                {signed(total)} {p.paidCents > 0 && <>({pct(total / p.paidCents)})</>}
              </span>
            </div>
          </div>
          {anySale && (
            <section className="block" style={{ marginBottom: 16 }}>
              <h2>Ventes</h2>
              <div className="scroll-x">
                <table className="table">
                  <thead>
                    <tr>
                      <th className="hide-s">Date</th>
                      <th>Vente</th>
                      <th className="right">Reçu</th>
                      <th className="right">Coût</th>
                      <th className="right">Gain</th>
                    </tr>
                  </thead>
                  <tbody>
                    {p.sales.map((s) => (
                      <tr key={s.id} className="click" onClick={() => select(s.key)}>
                        <td className="num muted hide-s">{shortDay(s.day)}</td>
                        <td className="mv-name">
                          <div className="ellipsis">
                            {s.qty > 1 && <span className="num">{s.qty} × </span>}
                            {s.name}
                          </div>
                          <div className="muted ellipsis" style={{ fontSize: 11.5 }}>
                            {[s.code, s.detail.replace("normal", "non-foil")].filter(Boolean).join(", ")}
                          </div>
                        </td>
                        <td className="right">
                          <PaidField kind="sale" id={s.id} cents={s.receivedCents} label={`Prix de vente de ${s.name}`} />
                        </td>
                        <td className="right num">{s.costCents === null ? <span className="faint" title="Le prix payé de ces exemplaires n'est pas saisi">inconnu</span> : money(s.costCents)}</td>
                        <td className="right">
                          {s.costCents === null ? <span className="num faint">—</span> : <span className={`num ${trend(s.receivedCents - s.costCents)}`}>{signed(s.receivedCents - s.costCents)}</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}
          {p.lines.length > 0 && (
            <>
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
            </>
          )}
          <p className="muted" style={{ fontSize: 12, marginTop: 14, maxWidth: "80ch" }}>
            Ne compte que les achats dont le prix est saisi, à la cote du jour. Un coffret ouvert vaut les cartes qu'il contenait. Une vente prend les exemplaires achetés de la même carte, du plus ancien au
            plus récent. Une carte échangée ou retirée sans prix de vente compte encore : retire son prix pour l'écarter.
            {p.unknownSales > 0 && <> {p.unknownSales} vente(s) dont le coût n'est pas connu, hors du gain réalisé.</>}
            {p.unpriced > 0 && <> {p.unpriced} achat(s) sans cote aujourd'hui, comptés pour zéro.</>}
          </p>
        </>
      )}
    </div>
  );
}
