import { Link } from "react-router-dom";
import { useMemo, useState } from "react";
import { ApiError, LANGS, api, useBinders, useCardDetail, useWishes, useWrite, type Binder, type Card, type Finish } from "./api";
import { CHART_COLORS, LineChart } from "./charts";
import { useCards } from "./data";
import { cardValue, owned, shiny } from "./derive";
import { code, shortDay } from "./format";
import { MetaField, WatchField } from "./notices";
import { PaidField } from "./paid";
import { parseEuros } from "./format";
import { Counter, Delta, Domains, FINISH_LABEL, Money, OriginSelect, Rarity, useOrigin, usePref, useShell } from "./ui";

/** The inspector: one card, its copies by finish and language, its price curve and its journal. */
export function CardPanel({ cardKey, onClose }: { cardKey: string; onClose: () => void }) {
  const { byKey } = useCards();
  const card = byKey.get(cardKey);
  if (!card) {
    return (
      <div className="insp">
        <div className="row">
          <span className="grow muted">Carte introuvable</span>
          <button className="btn ghost small" onClick={onClose}>
            Fermer
          </button>
        </div>
      </div>
    );
  }
  // Keyed by card: nothing typed or unfolded for one card carries over to the next.
  return <Panel key={card.key} card={card} onClose={onClose} />;
}

/** Shrinks a photo in the browser and sends it twice: the full picture and its thumbnail, both JPEG. */
async function sendPhoto(key: string, file: File) {
  const bitmap = await createImageBitmap(file).catch(() => null);
  if (!bitmap) throw new ApiError("Cette image ne se lit pas.", 400);
  const shrink = (width: number) =>
    new Promise<Blob>((resolve, reject) => {
      const w = Math.min(width, bitmap.width);
      const canvas = document.createElement("canvas");
      canvas.width = w;
      canvas.height = Math.round((bitmap.height * w) / bitmap.width);
      canvas.getContext("2d")!.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      canvas.toBlob((b) => (b ? resolve(b) : reject(new ApiError("Cette image ne se convertit pas.", 400))), "image/jpeg", 0.85);
    });
  await api.cardImage(key, "thumb", await shrink(256));
  await api.cardImage(key, "full", await shrink(900));
}

function Panel({ card, onClose }: { card: Card; onClose: () => void }) {
  const detail = useCardDetail(card.key);
  const wishes = useWishes();
  const { toast } = useShell();
  const fail = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const [origin] = useOrigin();
  const move = useWrite(api.move);
  const photo = useWrite((file: File) => sendPhoto(card.key, file));
  const undo = useWrite(api.undo);
  const wish = useWrite((on: boolean) => (on ? api.wish(card.key, 1, "") : api.unwish(card.key)));
  const binders = useBinders();
  const file = useWrite((b: Binder) => api.saveBinder({ ...b, cards: b.cards.includes(card.key) ? b.cards.filter((k) => k !== card.key) : [...b.cards, card.key] }));
  const wished = wishes.data?.some((w) => w.key === card.key) ?? false;

  const lines = useMemo(() => {
    const h = detail.data?.history ?? [];
    return (["normal", "foil"] as const)
      .map((finish, i) => ({
        name: FINISH_LABEL[finish],
        color: CHART_COLORS[i],
        points: h.filter((p) => p.finish === finish).map((p) => ({ day: p.day, value: p.price / 100 })),
      }))
      .filter((l) => l.points.length > 0);
  }, [detail.data]);

  // Languages shown: the preferred one, plus any already owned.
  const [confirmUndo, setConfirmUndo] = useState<number | null>(null);
  // What the next copy added cost; said once, used once.
  const [payText, setPayText] = useState("");
  const pay = parseEuros(payText);
  const [sellText, setSellText] = useState("");
  const sell = parseEuros(sellText);
  const [foil] = usePref<"on" | "off">("foil", "on");
  const market = card.finishes.find((f) => f.product)?.product;

  return (
    <div className="insp">
      <div className="row" style={{ flexWrap: "wrap", justifyContent: "flex-end" }}>
        <span className="num muted" style={{ flex: "1 0 auto" }}>{code(card.set, card.number)}</span>
        <button className={`btn small ${wished ? "primary" : "ghost"}`} onClick={() => wish.mutate(!wished, { onError: fail })} title="Carte voulue">
          {wished ? "★ Voulue" : "☆ Wishlist"}
        </button>
        <Link className="btn ghost small" to={`/traduire?carte=${encodeURIComponent(card.key)}`} onClick={onClose} title="Lire cette carte en chinois ou en anglais, à montrer à un adversaire">
          Traduire
        </Link>
        {market && (
          <a className="btn small market" href={`https://www.cardmarket.com/fr/Riftbound/Products?idProduct=${market}`} target="_blank" rel="noreferrer" title="Ouvrir la page de cette carte sur Cardmarket, dans un nouvel onglet">
            Voir sur Cardmarket
          </a>
        )}
        <button className="btn ghost small" onClick={onClose} aria-label="Fermer la fiche">
          ✕
        </button>
      </div>
      {/* The thumbnail, already loaded by the grid, stands in until the full picture arrives. */}
      {card.img && (
        <span className={foil === "on" && shiny(card) ? "foil big" : undefined} style={{ display: "block" }}>
          <img className="full" src={card.img} alt={card.name} decoding="async" style={card.thumb ? { backgroundImage: `url("${card.thumb}")`, backgroundSize: "cover" } : undefined} />
          {foil === "on" && shiny(card) && <span className="sheen" aria-hidden="true" />}
        </span>
      )}
      {card.off && (
        <label className="btn" style={{ alignSelf: "flex-start" }}>
          {photo.isPending ? "Envoi…" : card.img ? "Changer la photo" : "Ajouter une photo"}
          <input
            type="file"
            accept="image/*"
            hidden
            disabled={photo.isPending}
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) photo.mutate(file, { onSuccess: () => toast("Photo enregistrée."), onError: fail });
            }}
          />
        </label>
      )}
      <div>
        <div className="title">{card.name}</div>
        <div className="row muted wrap" style={{ marginTop: 4 }}>
          <Rarity value={card.rarity} /> {card.rarity || "—"} · {[card.supertype, card.type].filter(Boolean).join(" ") || "—"}
          <Domains list={card.domains} />
          {card.variant && card.variant !== "Standard" && <span className="tag">{card.variant}</span>}
          {card.base && <span className="tag gold">set de base</span>}
        </div>
      </div>

      {(binders.data?.length ?? 0) > 0 && (
        <div className="row wrap" style={{ gap: 6 }}>
          <span className="muted">Classeurs</span>
          {binders.data!.map((b) => {
            const inside = b.cards.includes(card.key);
            return (
              <button
                key={b.id}
                className={`btn small ${inside ? "wish-on" : ""}`}
                aria-pressed={inside}
                disabled={file.isPending}
                onClick={() => file.mutate(b, { onSuccess: () => toast(inside ? `Retirée de ${b.name}.` : `Rangée dans ${b.name}.`), onError: fail })}
              >
                {inside ? "✓ " : "+ "}
                {b.name}
              </button>
            );
          })}
        </div>
      )}

      <dl className="kv">
        <dt>Possédées</dt>
        <dd className="num">{owned(card)}</dd>
        <dt>Valeur</dt>
        <dd>
          <Money cents={cardValue(card)} />
        </dd>
        {(card.energy !== null || card.might !== null || card.power !== null) && (
          <>
            <dt>Énergie · Puissance · Force</dt>
            <dd className="num">
              {card.energy ?? "—"} · {card.power ?? "—"} · {card.might ?? "—"}
            </dd>
          </>
        )}
      </dl>

      {owned(card) > 0 && <WatchField key={card.key} card={card} />}
      <MetaField key={`meta-${card.key}`} card={card} />

      <div className="row wrap muted" style={{ fontSize: 12, gap: "8px 14px" }}>
        <label className="row">
          Origine des ajouts <OriginSelect />
        </label>
        <label className="row">
          Payé l'unité
          <input className={`input num paid ${pay ? "on" : ""}`} inputMode="decimal" placeholder="— €" value={payText} onChange={(e) => setPayText(e.target.value)} aria-label="Prix payé pour le prochain exemplaire ajouté, en euros" />
        </label>
        <label className="row" title="Rempli, le prochain « − » est une vente à ce prix">
          Vendu l'unité
          <input className={`input num paid ${sell ? "on" : ""}`} inputMode="decimal" placeholder="— €" value={sellText} onChange={(e) => setSellText(e.target.value)} aria-label="Prix de vente du prochain exemplaire retiré, en euros" />
        </label>
      </div>
      {card.finishes.map((f) => (
        <div className="finish" key={f.id}>
          <div className="row">
            <strong>{FINISH_LABEL[f.finish]}</strong>
            {f.finish === card.baseFinish && card.base && <span className="tag">référence</span>}
            {f.carried && <span className="tag" title="Pas de cote fraîche : dernière connue">reportée</span>}
            {f.suspect && <span className="tag" title="Saut de prix à confirmer">suspecte</span>}
            <span className="grow" />
            <Money cents={f.price} />
            {f.price !== null && f.prev !== null && f.price !== f.prev && <Delta cents={f.price - f.prev} />}
          </div>
          <div className="langs">
            {LANGS.map((lang) => (
              <label key={lang}>
                {lang}
                <Counter
                  value={f.own[lang] ?? 0}
                  busy={move.isPending}
                  onAdd={() => {
                    if (Number.isNaN(pay)) return toast("Prix payé invalide");
                    move.mutate({ key: card.key, finish: f.finish, lang, qty: 1, origin, paidCents: pay }, { onSuccess: () => setPayText(""), onError: fail });
                  }}
                  onRemove={() => {
                    if (Number.isNaN(sell)) return toast("Prix de vente invalide");
                    if (sell) return move.mutate({ key: card.key, finish: f.finish, lang, qty: -1, origin: "vente", receivedCents: sell }, { onSuccess: () => setSellText(""), onError: fail });
                    move.mutate({ key: card.key, finish: f.finish, lang, qty: -1, origin: "correction" }, { onError: fail });
                  }}
                />
              </label>
            ))}
          </div>
          {f.price === null || f.manual !== null || !f.linked ? <ManualPrice key={f.id} finish={f} /> : null}
        </div>
      ))}

      <div>
        <h2 style={{ marginBottom: 6 }}>Cote</h2>
        {detail.isPending ? (
          <div className="chart small skeleton" />
        ) : lines.length === 0 ? (
          <div className="muted">Pas encore de relevé pour cette carte.</div>
        ) : lines.every((l) => l.points.length < 2) ? (
          <div className="muted">Un seul relevé pour l'instant : la courbe se dessinera au fil des jours.</div>
        ) : (
          <LineChart lines={lines} className="chart small" />
        )}
      </div>

      <div>
        <h2 style={{ marginBottom: 6 }}>Journal</h2>
        {detail.isPending ? (
          <div className="skeleton" style={{ height: 28 }} />
        ) : (detail.data?.movements.length ?? 0) === 0 ? (
          <div className="muted">Aucun mouvement.</div>
        ) : (
          <table className="table">
            <tbody>
              {detail.data!.movements.map((m) => (
                <tr key={m.id} className={m.undone || m.reverses ? "dim" : ""}>
                  <td className="num">{shortDay(m.day)}</td>
                  <td className="num">{m.qty > 0 ? `+${m.qty}` : m.qty}</td>
                  <td className="muted">
                    {FINISH_LABEL[m.finish]} · {m.lang}
                    {m.origin ? ` · ${m.origin}` : ""}
                  </td>
                  <td className="right">
                    {m.undone || m.reverses ? null : m.qty > 0 ? (
                      <PaidField kind="movement" id={m.id} cents={m.paidCents} label="Prix payé pour cet ajout" />
                    ) : (
                      <PaidField kind="sale" id={m.id} cents={m.receivedCents} label="Prix de vente de ce retrait" />
                    )}
                  </td>
                  <td className="right">
                    {!m.undone && !m.reverses && (
                      <button
                        className={`btn small ${confirmUndo === m.id ? "danger" : "ghost"}`}
                        onClick={() => {
                          if (m.batch && confirmUndo !== m.id) return setConfirmUndo(m.id);
                          setConfirmUndo(null);
                          undo.mutate(m.id, { onSuccess: (l) => toast(l.length > 1 ? `Lot annulé (${l.length} cartes).` : "Mouvement annulé."), onError: fail });
                        }}
                      >
                        {confirmUndo === m.id ? "Confirmer : tout le lot" : m.batch ? "Annuler le lot" : "Annuler"}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

/** A hand-entered quote, for a card no source prices. */
function ManualPrice({ finish }: { finish: Finish }) {
  const [text, setText] = useState(finish.manual === null ? "" : (finish.manual / 100).toFixed(2));
  const { toast } = useShell();
  const save = useWrite((cents: number | null) => api.manual(finish.id, cents));
  const submit = () => {
    const t = text.trim().replace(",", ".");
    const cents = t === "" ? null : Math.round(parseFloat(t) * 100);
    if (cents !== null && (!Number.isFinite(cents) || cents < 0)) return toast("Cote invalide");
    save.mutate(cents, { onSuccess: () => toast(cents === null ? "Cote manuelle retirée" : "Cote enregistrée"), onError: () => toast("Erreur") });
  };
  return (
    <div className="row muted" style={{ fontSize: 12 }}>
      <span className="grow">{finish.linked ? "Cote à la main (si la source n'en donne pas)" : "Sans cote Cardmarket : cote à la main"}</span>
      <input className="input num" style={{ width: 80 }} value={text} onChange={(e) => setText(e.target.value)} onKeyDown={(e) => e.key === "Enter" && submit()} placeholder="€" inputMode="decimal" />
      <button className="btn small" onClick={submit} disabled={save.isPending}>
        OK
      </button>
    </div>
  );
}
