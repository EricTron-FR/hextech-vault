import { useMemo } from "react";
import { useRises } from "../api";
import { useCards } from "../data";
import { code, money, shortDay } from "../format";
import { Delta, Loading, Seg, Thumb, usePref, useShell } from "../ui";

type Period = "7" | "30" | "0";
type Scope = "all" | "mine";

/** The cards whose quote rose most, per copy, shown large: the ones worth a look, maybe a sale. */
export function Rises() {
  const [period, setPeriod] = usePref<Period>("rises-period", "7");
  const [scope, setScope] = usePref<Scope>("rises-scope", "all");
  const rises = useRises(Number(period), scope === "mine");
  const { cards } = useCards();
  const { select, selected } = useShell();
  const byKey = useMemo(() => new Map(cards.map((c) => [c.key, c])), [cards]);
  const r = rises.data;

  return (
    <div className="page">
      <div className="head">
        <h1>Hausses</h1>
        <Seg value={period} onChange={setPeriod} options={[["7", "7 j"], ["30", "30 j"], ["0", "Depuis le début"]]} />
        <Seg value={scope} onChange={setScope} options={[["all", "Tout le catalogue"], ["mine", "Mes cartes"]]} />
      </div>
      {!r ? (
        <Loading error={rises.error} />
      ) : !r.since ? (
        <p className="empty">Aucun relevé de prix pour l'instant : la page se remplit dès le premier.</p>
      ) : (
        <>
          <p className="muted" style={{ marginTop: 0 }}>
            Écart d'une carte depuis le {shortDay(r.since)}, la plus forte hausse d'abord. Les cartes françaises et chinoises sont cotées au prix de la version anglaise.
          </p>
          {r.list.length === 0 ? (
            <p className="empty">{scope === "mine" ? "Aucune de tes cartes n'a monté sur cette période." : "Aucune hausse sur cette période."}</p>
          ) : (
            <div className="wish-grid rises">
              {r.list.map((m) => {
                const card = byKey.get(m.key);
                return (
                  <div key={m.key + m.finish} className={`tile ${selected === m.key ? "sel" : ""}`}>
                    <div onClick={() => select(m.key)}>
                      {card ? <Thumb card={card} /> : <div className="noart">{m.name}</div>}
                      {m.qty > 0 && <span className="copies num">×{m.qty} chez toi</span>}
                    </div>
                    <div className="rise-gain">
                      <Delta cents={m.delta} ratio={m.prev > 0 ? m.delta / m.prev : undefined} />
                    </div>
                    <div className="foot">
                      <span className="num">{code(m.set, m.number)}</span>
                      <span className="num price">
                        {money(m.prev)} → {money(m.price)}
                      </span>
                    </div>
                    <div className="row wish-name" style={{ gap: 6 }}>
                      <span className="ellipsis">{m.name}</span>
                      {m.finish === "foil" && <span className="tag foil">foil</span>}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </>
      )}
    </div>
  );
}
