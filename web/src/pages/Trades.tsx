import { useMemo, useState } from "react";
import { copyText } from "../copy";
import { useCards } from "../data";
import { byNumber, tradeList } from "../derive";
import { code, money } from "../format";
import { sharePng, sheetPng } from "../sheet";
import { FINISH_LABEL, Loading, Money, Seg, usePref, useShell } from "../ui";
import { TradeBalance } from "./TradeBalance";

/** The doubles beyond the objective are, by themselves, the cards available for trade. */
export function Trades() {
  const { cards, isLoading, error } = useCards();
  const [keep, setKeep] = usePref<"1" | "3">("tradeKeep", "1");
  const { select, toast } = useShell();
  const [drawing, setDrawing] = useState(false);
  const [tab, setTab] = usePref<"doubles" | "balance">("tradeTab", "doubles");
  const list = useMemo(() => tradeList([...cards].sort(byNumber), Number(keep)), [cards, keep]);
  if (isLoading || error) return <div className="page"><Loading error={error} /></div>;
  const copies = list.reduce((n, t) => n + t.qty, 0);
  const value = list.reduce((n, t) => n + t.qty * (t.price ?? 0), 0);
  const copy = async () => {
    const text = list.map((t) => `${t.qty} ${code(t.card.set, t.card.number)} ${t.card.name}${t.finish === "foil" ? " (foil)" : ""} [${t.lang}]`).join("\n");
    if (await copyText(text)) toast(`${list.length} lignes copiées.`);
    else toast("Copie refusée par le navigateur.");
  };
  const png = async () => {
    setDrawing(true);
    try {
      const day = new Date().toLocaleDateString("fr-FR");
      const items = list.map((t) => ({ card: t.card, price: t.price, caption: `×${t.qty} · ${FINISH_LABEL[t.finish]} · ${t.lang}` }));
      const blob = await sheetPng("Mes cartes à échanger", `${copies} exemplaires · ${money(value)} · ${day}`, items);
      if ((await sharePng(blob, "riftbound-echanges.png")) === "saved") toast("Image enregistrée dans les téléchargements.");
    } catch (e) {
      toast(e instanceof Error ? e.message : "L'image n'a pas pu être créée.");
    } finally {
      setDrawing(false);
    }
  };
  return (
    <div className="page">
      <div className="head">
        <h1>Échanges</h1>
        <Seg value={tab} onChange={setTab} options={[["doubles", "Mes doublons"], ["balance", "Bilan d'un échange"]]} />
      </div>
      {tab === "balance" ? (
        <TradeBalance />
      ) : (
        <>
      <div className="head">
        <span className="muted">Je garde</span>
        <Seg value={keep} onChange={setKeep} options={[["1", "1 exemplaire (set)"], ["3", "3 exemplaires (playset)"]]} />
        <button className="btn" onClick={copy} disabled={list.length === 0}>
          Copier la liste
        </button>
        <button className="btn" onClick={png} disabled={drawing || list.length === 0}>
          {drawing ? "Image…" : "Image PNG"}
        </button>
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Exemplaires disponibles</span>
          <span className="num">{copies}</span>
        </div>
        <div className="stat">
          <span className="label">Valeur</span>
          <Money cents={value} />
        </div>
      </div>
      {list.length === 0 ? (
        <p className="empty">Aucun doublon au-delà de l'objectif.</p>
      ) : (
        <div className="scroll-x">
          <table className="table">
            <thead>
              <tr>
                <th className="right">Dispo</th>
                <th>N°</th>
                <th>Nom</th>
                <th className="hide-s">Finition</th>
                <th className="hide-s">Langue</th>
                <th className="right hide-s">Cote</th>
                <th className="right">Valeur</th>
              </tr>
            </thead>
            <tbody>
              {list.map((t) => (
                <tr key={t.card.key + t.finish + t.lang} className="click" onClick={() => select(t.card.key)}>
                  <td className="right num">×{t.qty}</td>
                  <td className="num">{code(t.card.set, t.card.number)}</td>
                  <td className="ellipsis" style={{ maxWidth: 260 }}>
                    {t.card.name}
                    <div className="muted only-s" style={{ fontSize: 11.5 }}>
                      {FINISH_LABEL[t.finish]}, {t.lang}
                    </div>
                  </td>
                  <td className="muted hide-s">{FINISH_LABEL[t.finish]}</td>
                  <td className="num muted hide-s">{t.lang}</td>
                  <td className="right hide-s">
                    <Money cents={t.price} />
                  </td>
                  <td className="right">
                    <Money cents={t.price === null ? null : t.price * t.qty} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
        </>
      )}
    </div>
  );
}
