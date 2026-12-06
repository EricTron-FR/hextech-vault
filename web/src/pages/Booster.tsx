import { useState } from "react";
import { Link } from "react-router-dom";
import { ApiError, api, useWrite, type Lang } from "../api";
import { useCards } from "../data";
import { money, parseEuros, signed, trend } from "../format";
import { CardPicker, ClearButton, LineList, addLine, useDraft } from "../picker";
import { tradeBalance, type TradeLine } from "../picks";
import { LangSelect, Loading, Money, useLang, useShell } from "../ui";

/** A booster typed card after card: what it is worth is known before it joins the collection. */
export function Booster() {
  const { cards, byKey, isLoading, error } = useCards();
  const { toast } = useShell();
  const [lang, setLang] = useLang();
  const [lines, setLines] = useDraft<TradeLine[]>("booster", []);
  const [paidText, setPaidText] = useState("");
  const paid = parseEuros(paidText);
  const save = useWrite(async (arg: { lines: TradeLine[]; lang: Lang; paid: number | null }) => {
    // The price of the booster is shared between its cards, copy by copy; the cents left over go to the last line.
    const copies = arg.lines.reduce((n, l) => n + l.qty, 0);
    let left = arg.paid ?? 0;
    for (const [i, l] of arg.lines.entries()) {
      const part = arg.paid === null ? null : i === arg.lines.length - 1 ? left : Math.floor((arg.paid * l.qty) / copies);
      if (part !== null) left -= part;
      await api.move({ key: l.key, finish: l.finish, lang: arg.lang, qty: l.qty, origin: "booster", paidCents: part });
    }
  });
  if (isLoading || error) return <div className="page"><Loading error={error} /></div>;
  const count = lines.reduce((n, l) => n + l.qty, 0);
  const { get: value, unpriced } = tradeBalance([], lines, byKey);
  const best = [...lines].sort((a, b) => (byKey.get(b.key)?.finishes.find((f) => f.finish === b.finish)?.price ?? 0) - (byKey.get(a.key)?.finishes.find((f) => f.finish === a.finish)?.price ?? 0))[0];

  const record = () =>
    save.mutate(
      { lines, lang, paid: Number.isNaN(paid) ? null : paid },
      {
        onSuccess: () => {
          toast(`${count} cartes ajoutées à la collection : un booster à ${money(value)}.`);
          setLines([]);
          setPaidText("");
        },
        onError: (e) => toast(`${e instanceof ApiError ? e.message : "Erreur"} Vérifie le journal : une partie a pu être ajoutée.`),
      },
    );

  return (
    <div className="page" style={{ maxWidth: 760 }}>
      <div className="head">
        <h1>
          <Link to="/coffrets" className="muted">
            Coffrets
          </Link>{" "}
          / Ouvrir un booster
        </h1>
        <LangSelect value={lang} onChange={setLang} />
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Cartes</span>
          <span className="num">{count}</span>
        </div>
        <div className="stat">
          <span className="label">Valeur du booster</span>
          <Money cents={value} />
        </div>
        {best && byKey.get(best.key) && (
          <div className="stat">
            <span className="label">Meilleure carte</span>
            <span className="ellipsis" style={{ maxWidth: 220 }}>{byKey.get(best.key)!.name}</span>
          </div>
        )}
      </div>
      <label className="row" style={{ marginBottom: 12 }}>
        <span className="muted">Prix payé pour le booster</span>
        <input className={`input num paid ${paid && !Number.isNaN(paid) ? "on" : ""}`} inputMode="decimal" placeholder="— €" value={paidText} onChange={(e) => setPaidText(e.target.value)} aria-label="Prix payé pour le booster, en euros" />
        {paid !== null && !Number.isNaN(paid) && count > 0 && <span className={`num ${trend(value - paid)}`}>{signed(value - paid)}</span>}
      </label>
      <CardPicker cards={cards} onPick={(c) => setLines(addLine(lines, c))} placeholder="Carte tirée : nom ou numéro (ven 27), puis Entrée" />
      <LineList lines={lines} onChange={setLines} byKey={byKey} empty="Tape les cartes du booster une à une. Rien n'entre dans la collection avant d'enregistrer." />
      {unpriced > 0 && <p className="muted">{unpriced} carte(s) sans cote, comptées pour zéro.</p>}
      {lines.length > 0 && (
        <div className="row wrap" style={{ marginTop: 14 }}>
          <button className="btn primary" onClick={record} disabled={save.isPending}>
            {save.isPending ? "Ajout…" : `Ajouter ces ${count} cartes à la collection (${lang})`}
          </button>
          <ClearButton onClear={() => setLines([])} disabled={save.isPending} />
        </div>
      )}
    </div>
  );
}
