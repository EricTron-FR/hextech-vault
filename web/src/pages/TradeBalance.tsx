import { ApiError, api, useWrite, LANGS, type Card, type Lang } from "../api";
import { useCards } from "../data";
import { owned } from "../derive";
import { money } from "../format";
import { CardPicker, ClearButton, LineList, addLine, useDraft } from "../picker";
import { tradeBalance, type TradeLine } from "../picks";
import { Money, useLang, useShell } from "../ui";

const isOwned = (c: Card) => owned(c) > 0;

/** What I give against what I receive, at today's quotes. Recording it moves the cards in the collection. */
export function TradeBalance() {
  const { cards, byKey } = useCards();
  const { toast } = useShell();
  const [lang] = useLang();
  const [give, setGive] = useDraft<TradeLine[]>("tradeGive", []);
  const [get, setGet] = useDraft<TradeLine[]>("tradeGet", []);
  const b = tradeBalance(give, get, byKey);

  // Copies leave from the languages they are held in, English first.
  const leaving = (l: TradeLine): { lang: Lang; qty: number }[] | null => {
    const f = byKey.get(l.key)?.finishes.find((x) => x.finish === l.finish);
    let left = l.qty;
    const out: { lang: Lang; qty: number }[] = [];
    for (const lg of LANGS) {
      const n = Math.min(left, f?.own[lg] ?? 0);
      if (n > 0) out.push({ lang: lg, qty: n });
      left -= n;
    }
    return left === 0 ? out : null;
  };
  const short = give.find((l) => leaving(l) === null);

  const save = useWrite(async () => {
    for (const l of give) for (const part of leaving(l)!) await api.move({ key: l.key, finish: l.finish, lang: part.lang, qty: -part.qty, origin: "échange" });
    for (const l of get) await api.move({ key: l.key, finish: l.finish, lang, qty: l.qty, origin: "échange" });
  });
  const record = () =>
    save.mutate(undefined, {
      onSuccess: () => {
        toast("Échange enregistré : la collection est à jour.");
        setGive([]);
        setGet([]);
      },
      onError: (e) => toast(`${e instanceof ApiError ? e.message : "Erreur"} Vérifie le journal : une partie a pu être enregistrée.`),
    });

  const empty = give.length === 0 && get.length === 0;
  return (
    <>
      <div className="stats">
        <div className="stat">
          <span className="label">Je donne</span>
          <Money cents={b.give} />
        </div>
        <div className="stat">
          <span className="label">Je reçois</span>
          <Money cents={b.get} />
        </div>
        <div className="stat">
          <span className="label">{b.diff >= 0 ? "En ma faveur" : "En sa faveur"}</span>
          <span className={`num ${empty || b.diff === 0 ? "" : b.diff > 0 ? "up" : "down"}`}>{money(Math.abs(b.diff))}</span>
        </div>
      </div>
      <div className="grid2">
        <section className="block" style={{ padding: 12, overflow: "visible" }}>
          <h2 style={{ padding: "0 2px 10px", border: 0 }}>Je donne</h2>
          <CardPicker cards={cards} only={isOwned} onPick={(c) => setGive(addLine(give, c))} placeholder="Une de mes cartes : nom ou numéro" />
          <LineList lines={give} onChange={setGive} byKey={byKey} empty="Cherche parmi tes cartes celles que tu donnes." />
        </section>
        <section className="block" style={{ padding: 12, overflow: "visible" }}>
          <h2 style={{ padding: "0 2px 10px", border: 0 }}>Je reçois</h2>
          <CardPicker cards={cards} onPick={(c) => setGet(addLine(get, c))} placeholder="Une carte du catalogue : nom ou numéro" />
          <LineList lines={get} onChange={setGet} byKey={byKey} empty="Cherche les cartes qu'on te propose." />
        </section>
      </div>
      {b.unpriced > 0 && <p className="muted">{b.unpriced} ligne(s) sans cote, comptées pour zéro : le bilan est incomplet.</p>}
      {short && <p className="error">Tu n'as pas {short.qty} exemplaire(s) de {byKey.get(short.key)?.name ?? short.key} dans cette finition.</p>}
      {!empty && (
        <div className="row wrap" style={{ marginTop: 14 }}>
          <button className="btn primary" onClick={record} disabled={save.isPending || Boolean(short)}>
            {save.isPending ? "Enregistrement…" : "Échange fait : mettre à jour ma collection"}
          </button>
          <ClearButton onClear={() => (setGive([]), setGet([]))} disabled={save.isPending} />
          <span className="muted" style={{ fontSize: 12 }}>
            Les cartes reçues entrent en {lang}. Le bilan reste sur cet appareil tant qu'il n'est pas enregistré ou effacé.
          </span>
        </div>
      )}
    </>
  );
}
