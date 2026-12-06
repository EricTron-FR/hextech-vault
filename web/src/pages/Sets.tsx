import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useSets, type SetRow } from "../api";
import { useCards } from "../data";
import { SetStrip } from "../setmap";
import { Delta, Loading, Money, Progress, Spark } from "../ui";

export function completion(s: SetRow): { value: number; total: number; label: string } {
  return s.baseSize ? { value: s.baseOwned, total: s.baseSize, label: `${s.baseOwned}/${s.baseSize}` } : { value: s.ownedDistinct, total: s.total, label: `${s.ownedDistinct}/${s.total}` };
}

export function SetsTable({ sets, compact = false }: { sets: SetRow[]; compact?: boolean }) {
  const go = useNavigate();
  const { bySet } = useCards();
  return (
    <div className="scroll-x">
      <table className="table">
        <thead>
          <tr>
            <th>Set</th>
            <th>Complétion</th>
            {!compact && <th className="right hide-s">Hors set</th>}
            <th className="right">Possédé</th>
            <th className="right hide-s">Reste à payer</th>
            {!compact && <th className="right hide-s">Full set</th>}
            {!compact && <th className="right hide-s">Jour</th>}
            {!compact && <th className="right hide-s">30 j</th>}
            {!compact && <th className="hide-s">Indice</th>}
          </tr>
        </thead>
        <tbody>
          {sets.map((s) => {
            const c = completion(s);
            return (
              <tr key={s.code} className={`click ${s.hidden ? "dim" : ""}`} onClick={() => go(`/sets/${s.code}`)}>
                <td className="set-name">
                  <Link to={`/sets/${s.code}`} className="row" onClick={(e) => e.stopPropagation()}>
                    <span className="num" style={{ width: 38 }}>
                      {s.code}
                    </span>
                    <span className="ellipsis">{s.name}</span>
                    {s.releasedOn && <span className="faint num hide-s">{s.releasedOn.slice(0, 4)}</span>}
                  </Link>
                </td>
                <td style={{ minWidth: 130 }}>
                  <div className="row">
                    <div className="grow">{s.baseSize && bySet.get(s.code) ? <SetStrip cards={bySet.get(s.code)!} /> : <Progress value={c.value} total={c.total} />}</div>
                    <span className="num">{c.label}</span>
                    {s.baseSize && s.baseOwned >= s.baseSize ? <span className="tag gold">complet</span> : null}
                  </div>
                </td>
                {!compact && <td className="right num hide-s">{s.baseSize ? `${s.extraOwned}/${s.extraTotal}` : <span className="faint">—</span>}</td>}
                <td className="right">
                  <Money cents={s.ownedCents} />
                </td>
                <td className="right hide-s">{s.baseSize ? <Money cents={s.remainingCents} /> : <span className="num faint">—</span>}</td>
                {!compact && <td className="right hide-s">{s.baseSize ? <Money cents={s.fullsetCents} /> : <span className="num faint">—</span>}</td>}
                {!compact && <td className="right hide-s">{s.market1 ? <Delta cents={s.market1} /> : <span className="num faint">—</span>}</td>}
                {!compact && <td className="right hide-s">{s.market30 ? <Delta cents={s.market30} /> : <span className="num faint">—</span>}</td>}
                {!compact && (
                  <td className="hide-s">
                    <Spark values={s.index} />
                  </td>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function Sets() {
  const sets = useSets();
  const [showHidden, setShowHidden] = useState(false);
  if (!sets.data) return <div className="page"><Loading error={sets.error} /></div>;
  const hidden = sets.data.filter((s) => s.hidden).length;
  // A set the catalogue announces without any card yet has nothing to show.
  const list = sets.data.filter((s) => (showHidden || !s.hidden) && s.total > 0);
  const main = list.filter((s) => s.baseSize);
  const annex = list.filter((s) => !s.baseSize);
  const sum = (f: (s: SetRow) => number) => list.reduce((n, s) => n + f(s), 0);
  return (
    <div className="page">
      <div className="head">
        <h1>Sets</h1>
        {hidden > 0 && (
          <button className="btn ghost" onClick={() => setShowHidden((v) => !v)}>
            {showHidden ? "Cacher les sets masqués" : `Afficher les ${hidden} masqués`}
          </button>
        )}
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Possédé</span>
          <Money cents={sum((s) => s.ownedCents)} />
        </div>
        <div className="stat">
          <span className="label">Reste à payer (sets de base)</span>
          <Money cents={sum((s) => (s.baseSize ? s.remainingCents : 0))} />
        </div>
        <div className="stat">
          <span className="label">Cartes de base</span>
          <span className="num">
            {sum((s) => s.baseOwned)}/{sum((s) => s.baseSize ?? 0)}
          </span>
        </div>
      </div>
      <SetsTable sets={main} />
      {annex.length > 0 && (
        <>
          <h2 style={{ margin: "22px 0 8px" }}>Promos, coffrets et ensembles annexes</h2>
          <SetsTable sets={annex} />
        </>
      )}
    </div>
  );
}
