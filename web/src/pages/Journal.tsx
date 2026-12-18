import { useState } from "react";
import { PaidField } from "../paid";
import { ApiError, api, useMovements, useWrite } from "../api";
import { code, shortDay } from "../format";
import { FINISH_LABEL, Loading, Money, useShell } from "../ui";

/** Every entry and removal, dated. Undoing writes the inverse line; nothing is deleted. */
export function Journal() {
  const [limit, setLimit] = useState(500);
  const moves = useMovements(limit);
  const { select, toast } = useShell();
  const undo = useWrite(api.undo);
  if (!moves.data) return <div className="page"><Loading error={moves.error} /></div>;
  return (
    <div className="page">
      <div className="head">
        <h1>Journal</h1>
        <a className="btn" href="/api/export/journal.csv">
          Exporter en CSV
        </a>
      </div>
      {moves.data.length === 0 ? (
        <p className="empty">Aucun mouvement pour l'instant.</p>
      ) : (
        <div className="scroll-x">
          <table className="table">
            <thead>
              <tr>
                <th>Date</th>
                <th className="right">Qté</th>
                <th className="hide-s">N°</th>
                <th>Nom</th>
                <th className="hide-s">Finition</th>
                <th className="hide-s">Langue</th>
                <th className="hide-s">Origine</th>
                <th className="right hide-s">Cote</th>
                <th className="right">Payé · vendu</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {moves.data.map((m) => (
                <tr key={m.id} className={`click ${m.undone || m.reverses ? "dim" : ""}`} onClick={() => select(m.key)}>
                  <td className="num">{shortDay(m.day)}</td>
                  <td className="right num">{m.qty > 0 ? `+${m.qty}` : m.qty}</td>
                  <td className="num hide-s">{code(m.set, m.number)}</td>
                  <td className="mv-name">
                    <div className="ellipsis">{m.name}</div>
                    <div className="num muted mv-code">{code(m.set, m.number)}</div>
                  </td>
                  <td className="muted hide-s">{FINISH_LABEL[m.finish]}</td>
                  <td className="num muted hide-s">{m.lang}</td>
                  <td className="muted hide-s">
                    {m.origin}
                    {m.batch ? " · lot" : ""}
                    {m.note ? ` · ${m.note}` : ""}
                  </td>
                  <td className="right hide-s">
                    <Money cents={m.priceCents} />
                  </td>
                  <td className="right">
                    {m.undone || m.reverses ? null : m.qty > 0 ? (
                      <>
                        <PaidField kind="movement" id={m.id} cents={m.paidCents} label={`Prix payé pour ${m.name}`} />
                        {m.paidCents !== null && <ResaleBox id={m.id} on={m.forResale} />}
                      </>
                    ) : (
                      <PaidField kind="sale" id={m.id} cents={m.receivedCents} label={`Prix de vente de ${m.name}`} />
                    )}
                  </td>
                  <td className="right">
                    {m.undone ? (
                      <span className="muted">annulé</span>
                    ) : m.reverses ? null : (
                      <button
                        className="btn ghost small"
                        disabled={undo.isPending}
                        onClick={(e) => {
                          e.stopPropagation();
                          undo.mutate(m.id, {
                            onSuccess: (lines) => toast(lines.length > 1 ? `Lot annulé (${lines.length} lignes).` : "Mouvement annulé."),
                            onError: (err) => toast(err instanceof ApiError ? err.message : "Erreur"),
                          });
                        }}
                      >
                        <span className="hide-s">{m.batch ? "Annuler le lot" : "Annuler"}</span>
                        <span className="mv-undo" aria-label={m.batch ? "Annuler le lot" : "Annuler"} title={m.batch ? "Annuler le lot" : "Annuler"}>
                          ↩{m.batch ? " lot" : ""}
                        </span>
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {moves.data.length >= limit && limit < 5000 && (
            <button className="btn" style={{ marginTop: 12 }} onClick={() => setLimit(Math.min(5000, limit + 1000))} disabled={moves.isFetching}>
              Afficher les lignes plus anciennes
            </button>
          )}
          {moves.data.length >= 5000 && <p className="muted">Au-delà de 5 000 lignes, le journal complet est dans l'export CSV.</p>}
        </div>
      )}
    </div>
  );
}

/** A line bought to be sold again: the advice follows it in « À vendre ». */
function ResaleBox({ id, on }: { id: number; on: boolean }) {
  const save = useWrite((v: boolean) => api.resale(id, v));
  return (
    <label className="row muted" style={{ gap: 4, fontSize: 12, justifyContent: "flex-end" }} title="Suivie dans Conseils, onglet À vendre">
      <input type="checkbox" checked={on} onChange={(e) => save.mutate(e.target.checked)} />
      pour revendre
    </label>
  );
}
