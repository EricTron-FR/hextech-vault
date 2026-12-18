import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { useAdvice, type AdviceItem } from "../api";
import { tabFromQuery, type AdviceTab } from "../advice";
import { useCards } from "../data";
import { code, money, shortDay } from "../format";
import { Loading, Seg, Thumb, useShell } from "../ui";

/** Cards to buy to sell them later, those bought for that to sell now, and what became of past advice. */
export function Advice() {
  const advice = useAdvice();
  const [params, setParams] = useSearchParams();
  const tab = tabFromQuery(`?${params.toString()}`);
  const setTab = (t: AdviceTab) => setParams(t === "acheter" ? {} : { onglet: t }, { replace: true });
  const d = advice.data;
  const today = new Date().toISOString().slice(0, 10);

  return (
    <div className="page">
      <div className="head">
        <h1>Conseils</h1>
        <Seg
          value={tab}
          onChange={setTab}
          options={[
            ["acheter", "À acheter"],
            ["vendre", "À vendre"],
            ["bilan", "Bilan"],
          ]}
        />
      </div>
      {!d ? (
        <Loading error={advice.error} />
      ) : (
        <>
          {!d.firstReading ? (
            <p className="empty">Aucun relevé de prix pour l'instant : les conseils arrivent avec les premiers.</p>
          ) : (
            d.fullFrom > today && (
              <p className="muted" style={{ marginTop: 0 }}>
                Relevés depuis le {shortDay(d.firstReading)} : les signaux sur 30 jours démarrent le {shortDay(d.fullFrom)}.
              </p>
            )
          )}
          {tab === "acheter" && (
            <>
              <p className="muted" style={{ marginTop: 0 }}>
                Des cartes à acheter pour les revendre avant la rotation de leur set. Chacune dit pourquoi ; ce ne sont pas des
                prévisions.
              </p>
              <Grid list={d.buy} empty="Aucune carte ne réunit assez de signaux aujourd'hui." />
            </>
          )}
          {tab === "vendre" && (
            <>
              <p className="muted" style={{ marginTop: 0 }}>
                Les cartes notées « pour revendre » dans le Journal, quand vient le moment de les vendre.
              </p>
              <Grid list={d.sell} empty="Aucune de tes cartes achetées pour revendre n'est à vendre pour l'instant." />
            </>
          )}
          {tab === "bilan" &&
            d.records.map((r) => (
              <section key={r.after} style={{ marginBottom: 26 }}>
                <h2 style={{ marginBottom: 8 }}>À {r.after} jours</h2>
                {r.total === 0 ? (
                  <p className="empty">Aucun conseil d'achat n'a encore {r.after} jours.</p>
                ) : (
                  <>
                    <p>
                      {r.hits} sur {r.total} conseils ont couvert les frais.
                    </p>
                    <table className="table">
                      <tbody>
                        {r.list.map((o) => (
                          <tr key={o.id}>
                            <td>{shortDay(o.startedOn)}</td>
                            <td>
                              {o.name} <span className="muted num">{code(o.set, o.number)}</span>
                              {o.finish === "foil" && <span className="tag foil">foil</span>}
                            </td>
                            <td className="right num">
                              {money(o.price)} → {o.priceAfter ? money(o.priceAfter) : "—"}
                            </td>
                            <td className="right">{o.hit ? <span className="up">rentable</span> : <span className="muted">non</span>}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </>
                )}
              </section>
            ))}
        </>
      )}
    </div>
  );
}

function Grid({ list, empty }: { list: AdviceItem[]; empty: string }) {
  const { cards } = useCards();
  const { select, selected } = useShell();
  const byKey = useMemo(() => new Map(cards.map((c) => [c.key, c])), [cards]);
  if (list.length === 0) return <p className="empty">{empty}</p>;
  return (
    <div className="wish-grid rises">
      {list.map((a) => {
        const card = byKey.get(a.key);
        return (
          <div key={a.key + a.finish} className={`tile ${selected === a.key ? "sel" : ""}`}>
            <div onClick={() => select(a.key)}>
              {card ? <Thumb card={card} /> : <div className="noart">{a.name}</div>}
              {a.kind === "sell" && <span className="copies num">×{a.held} chez toi</span>}
            </div>
            <div className="row wish-name" style={{ gap: 6 }}>
              <span className="ellipsis">{a.name}</span>
              {a.finish === "foil" && <span className="tag foil">foil</span>}
            </div>
            <div className="foot">
              <span className="num">{code(a.set, a.number)}</span>
              <span className="num price">{money(a.price)}</span>
            </div>
            {a.low > 0 && <div className="muted num" style={{ fontSize: 12 }}>Offre la moins chère {money(a.low)}</div>}
            <ul className="advice-reasons">
              {a.reasons.map((r) => (
                <li key={r.signal}>{r.text}</li>
              ))}
            </ul>
            {a.kind === "buy" ? (
              <div className="advice-bottom">Rentable si revendue au-dessus de {money(a.breakeven)}</div>
            ) : (
              <div className={`advice-bottom ${a.netGain >= 0 ? "up" : "down"}`}>Gain net estimé : {money(a.netGain)} par carte</div>
            )}
          </div>
        );
      })}
    </div>
  );
}
