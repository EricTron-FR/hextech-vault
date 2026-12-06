import { useDeferredValue, useMemo, useState } from "react";
import { copyText } from "../copy";
import { ApiError, api, useWishes, useWrite, type Card, type Wish } from "../api";
import { useCards } from "../data";
import { byNumber, matches, refFinish } from "../derive";
import { cardmarketText, wishText } from "../picks";
import { code, money } from "../format";
import { PriceNotices } from "../notices";
import { Loading, Money, Thumb, useShell } from "../ui";

/** The price at or under which the owner is told, in the app. Empty = no alert. */
function Threshold({ wish, price }: { wish: Wish; price: number | null }) {
  const { toast } = useShell();
  const save = useWrite((maxCents: number | null) => api.wish(wish.key, wish.qty, wish.reason, maxCents));
  const [text, setText] = useState(wish.maxCents === null ? "" : (wish.maxCents / 100).toFixed(2).replace(".", ","));
  const commit = () => {
    const t = text.trim().replace(",", ".");
    const cents = t === "" ? null : Math.round(parseFloat(t) * 100);
    if (cents !== null && !(cents > 0)) return toast("Prix invalide");
    if (cents === wish.maxCents) return;
    save.mutate(cents, {
      onSuccess: () => toast(cents === null ? "Alerte retirée." : price !== null && price <= cents ? "Alerte posée : la carte est déjà sous ce prix." : "Alerte posée."),
      onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur"),
    });
  };
  return (
    <label className="wish-alert">
      <span className={wish.alertCents !== null ? "under" : "muted"}>{wish.alertCents !== null ? "Sous ton prix" : "Me prévenir sous"}</span>
      <input
        className="input num"
        style={{ width: 70, textAlign: "right", borderColor: wish.alertCents !== null ? "var(--accent)" : wish.maxCents !== null ? "var(--accent-dim)" : undefined }}
        inputMode="decimal"
        placeholder="— €"
        title="Compare au prix le plus bas proposé sur Cardmarket"
        aria-label="Me prévenir quand le prix le plus bas sur Cardmarket passe sous ce montant, en euros"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
      />
    </label>
  );
}

const SHOWN = 30;
const low = (c: Card) => refFinish(c)?.low ?? refFinish(c)?.price ?? null;

/** What sets a printing apart from the others of the same name: "Alt Art", "Promo (Chinese) · changsha top 8". Empty for the standard one. */
export function printing(c: Card): string {
  const variant = c.variant && c.variant !== "Standard" ? c.variant : "";
  const stem = `${c.set}-${c.number}`.toLowerCase();
  const detail = c.key.startsWith(stem + "-") ? c.key.slice(stem.length + 1).replace(/-?promo-?/g, " ").replace(/-/g, " ").trim() : "";
  return [variant, detail].filter(Boolean).join(" · ");
}
/** Standard printings first, then those with a price, then the rest: the many regional promos come last. */
/** The promos of Chinese tournaments: dozens per champion, none with a price. Left out of a search unless asked for; one sold on Cardmarket is not one of them. */
export const regional = (c: Card) => c.variant === "Promo (Chinese)" && !c.finishes.some((f) => f.linked);
const rank = (c: Card) => (c.base ? 0 : low(c) !== null ? 1 : 2);

/** The cards chosen by hand, with their pictures, and a search over the whole catalogue to choose more. */
export function Wishlist() {
  const { cards, byKey, isLoading, error } = useCards();
  const wishes = useWishes();
  const { select, selected, toast } = useShell();
  const wish = useWrite((key: string) => api.wish(key, 1, ""));
  const unwish = useWrite(api.unwish);
  const [query, setQuery] = useState("");
  const q = useDeferredValue(query).trim();
  const [promos, setPromos] = useState(false);
  const [importing, setImporting] = useState(false);
  const [pasted, setPasted] = useState("");
  const read = useMemo(() => wishText(pasted, cards), [pasted, cards]);
  const bring = useWrite(async (list: { key: string; qty: number }[]) => {
    for (const w of list) {
      const had = wishes.data?.find((x) => x.key === w.key);
      await api.wish(w.key, Math.max(w.qty, had?.qty ?? 0), had?.reason ?? "", had?.maxCents ?? null);
    }
  });

  const wanted = useMemo(
    () => (wishes.data ?? []).flatMap((w) => (byKey.get(w.key) ? [{ w, card: byKey.get(w.key)! }] : [])),
    [byKey, wishes.data],
  );
  const found = useMemo(() => (q.length < 2 ? [] : cards.filter((c) => matches(c, q)).sort((a, b) => rank(a) - rank(b) || byNumber(a, b))), [cards, q]);

  const hidden = promos ? 0 : found.filter(regional).length;
  const shown = promos ? found : found.filter((c) => !regional(c));

  if (isLoading || error) return <div className="page"><Loading error={error} /></div>;
  const has = new Set(wanted.map((x) => x.card.key));
  const total = wanted.reduce((n, x) => n + x.w.qty * (low(x.card) ?? 0), 0);
  const failed = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const copy = async () => {
    const text = wanted.map((x) => `${x.w.qty} ${code(x.card.set, x.card.number)} ${x.card.name}`).join("\n");
    if (await copyText(text)) toast(`${wanted.length} lignes copiées.`);
    else toast("Copie refusée par le navigateur.");
  };

  return (
    <div className="page">
      <div className="head">
        <h1>Wishlist</h1>
        <button className="btn" onClick={() => setImporting(!importing)}>
          Importer une liste
        </button>
        <button className="btn" onClick={copy} disabled={wanted.length === 0}>
          Copier la liste
        </button>
        <button
          className="btn"
          disabled={wanted.length === 0}
          title="Quantité et nom, une carte par ligne, à coller dans une liste d'envies Cardmarket"
          onClick={async () => {
            const text = cardmarketText(wanted.map((x) => ({ qty: x.w.qty, name: x.card.name })));
            if (await copyText(text)) toast(`${text.split("\n").length} lignes copiées au format Cardmarket.`);
    else toast("Copie refusée par le navigateur.");
          }}
        >
          Pour Cardmarket
        </button>
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Cartes voulues</span>
          <span className="num">{wanted.reduce((n, x) => n + x.w.qty, 0)}</span>
        </div>
        <div className="stat">
          <span className="label">Coût au prix bas</span>
          <Money cents={total} />
        </div>
      </div>
      <PriceNotices />
      {importing && (
        <section className="block" style={{ padding: 14, marginBottom: 18 }}>
          <textarea
            className="input"
            style={{ width: "100%", minHeight: 150, fontFamily: "var(--mono)", fontSize: 12.5, resize: "vertical" }}
            placeholder={"Colle ici une liste, une carte par ligne :\n\n2 Falling Star\nSeal of Rage\n…"}
            aria-label="Liste de cartes à ajouter à la wishlist"
            value={pasted}
            onChange={(e) => setPasted(e.target.value)}
            autoFocus
          />
          {read.unknown.length > 0 && <p style={{ margin: "10px 0 0", color: "var(--danger)" }}>Introuvables au catalogue, laissées de côté : {read.unknown.join(", ")}</p>}
          <div className="row wrap" style={{ marginTop: 10 }}>
            <button
              className="btn primary"
              disabled={bring.isPending || read.wishes.length === 0}
              onClick={() => bring.mutate(read.wishes, { onSuccess: () => (toast(`${read.wishes.length} cartes ajoutées à la wishlist.`), setPasted(""), setImporting(false)), onError: failed })}
            >
              Ajouter à la wishlist
              {read.wishes.length > 0 && <> · <span className="num">{read.wishes.length}</span> cartes</>}
            </button>
            <button className="btn ghost" onClick={() => setImporting(false)}>
              Fermer
            </button>
            <span className="muted" style={{ fontSize: 12 }}>Chaque nom prend son impression standard.</span>
          </div>
        </section>
      )}

      <input
        className="input"
        style={{ width: "100%", marginBottom: 14 }}
        type="search"
        placeholder="Chercher une carte à ajouter : nom, OGN-027…"
        aria-label="Chercher une carte à ajouter à la wishlist"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      {q.length >= 2 && (
        <section style={{ marginBottom: 26 }}>
          <h2 style={{ marginBottom: 10 }}>
            {found.length === 0 ? "Aucune carte ne correspond" : <>Résultats · <span className="num">{shown.length}</span></>}
          </h2>
          {(hidden > 0 || promos) && (
            <label className="row muted" style={{ gap: 6, marginBottom: 10 }}>
              <input type="checkbox" checked={promos} onChange={(e) => setPromos(e.target.checked)} />
              Afficher les promos régionales{hidden > 0 && <> (<span className="num">{hidden}</span> masquées)</>}
            </label>
          )}
          <div className="wish-grid small">
            {shown.slice(0, SHOWN).map((c) => (
              <div key={c.key} className={`tile ${selected === c.key ? "sel" : ""}`}>
                <div onClick={() => select(c.key)}>
                  <Thumb card={c} />
                </div>
                <div className="foot">
                  <span className="num">{code(c.set, c.number)}</span>
                  <span className="num price">{money(low(c))}</span>
                </div>
                <div className="ellipsis wish-name">{c.name}</div>
                <div className="ellipsis wish-name muted">{printing(c) || "Standard"}</div>
                {has.has(c.key) ? (
                  <button className="btn small wish-on" onClick={() => unwish.mutate(c.key, { onError: failed })}>
                    ★ Voulue
                  </button>
                ) : (
                  <button className="btn small" onClick={() => wish.mutate(c.key, { onError: failed })}>
                    ☆ Ajouter
                  </button>
                )}
              </div>
            ))}
          </div>
          {shown.length > SHOWN && <p className="muted" style={{ marginTop: 10 }}>{shown.length - SHOWN} autres cartes : précise la recherche.</p>}
        </section>
      )}

      {wanted.length === 0 ? (
        <p className="empty">Aucune carte voulue pour l'instant. Cherche une carte ci-dessus et touche ☆ Ajouter.</p>
      ) : (
        <section>
          {q.length >= 2 && <h2 style={{ marginBottom: 10 }}>Cartes voulues</h2>}
          <p className="muted" style={{ marginTop: 0, maxWidth: "70ch" }}>
            Indique un prix sous une carte : le matin où sa cote passe à ce prix ou en dessous, elle s'affiche en haut de cet écran et du tableau de bord.
          </p>
          <div className="wish-grid">
            {wanted.map(({ w, card }) => (
              <div key={card.key} className={`tile ${selected === card.key ? "sel" : ""}`}>
                <div onClick={() => select(card.key)}>
                  <Thumb card={card} />
                  {w.qty > 1 && <span className="copies num">×{w.qty}</span>}
                </div>
                <div className="foot">
                  <span className="num">{code(card.set, card.number)}</span>
                  <span className="num price">{money(low(card))}</span>
                </div>
                <div className="ellipsis wish-name">{card.name}</div>
                {printing(card) && <div className="ellipsis wish-name muted">{printing(card)}</div>}
                <Threshold wish={w} price={low(card)} />
                <button className="btn ghost small" onClick={() => unwish.mutate(card.key, { onError: failed })}>
                  Retirer
                </button>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
