import { Link } from "react-router-dom";
import { PaidField } from "../paid";
import { useState } from "react";
import { ApiError, api, useProducts, useWrite, type Lang, type Product } from "../api";
import { code, shortDay } from "../format";
import { FINISH_LABEL, LangSelect, Loading, Money, Seg, useShell } from "../ui";

/** Sealed products: a sealed copy is worth its sealed quote, an opened one the cards it held. */
export function Products() {
  const products = useProducts();
  const [query, setQuery] = useState("");
  const [scope, setScope] = useState<"owned" | "all">("all");
  const [open, setOpen] = useState<number | null>(null);
  if (!products.data) return <div className="page"><Loading error={products.error} /></div>;
  const owned = products.data.filter((p) => p.holdings.length > 0);
  const list = (scope === "owned" ? owned : products.data).filter((p) => p.name.toLowerCase().includes(query.trim().toLowerCase()));
  const sealedValue = owned.reduce((n, p) => n + p.holdings.filter((h) => h.state === "sealed").length * (p.priceCents ?? 0), 0);
  return (
    <div className="page">
      <div className="head">
        <h1>Coffrets et produits scellés</h1>
        <Link className="btn" to="/booster">
          Ouvrir un booster
        </Link>
        <Seg value={scope} onChange={setScope} options={[["all", "Tous"], ["owned", `Possédés (${owned.length})`]]} />
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Scellés possédés</span>
          <span className="num">{owned.reduce((n, p) => n + p.holdings.filter((h) => h.state === "sealed").length, 0)}</span>
        </div>
        <div className="stat">
          <span className="label">Valeur scellée</span>
          <Money cents={sealedValue} />
        </div>
      </div>
      <input className="input" style={{ width: "100%", maxWidth: 420, marginBottom: 10 }} placeholder="Rechercher un produit" value={query} onChange={(e) => setQuery(e.target.value)} type="search" />
      {list.length === 0 ? (
        <p className="empty">Aucun produit.</p>
      ) : (
        <div className="scroll-x">
          <table className="table">
            <thead>
              <tr>
                <th>Produit</th>
                <th className="right">Scellé</th>
                <th className="right hide-s">Cartes dedans</th>
                <th className="right">Possédés</th>
              </tr>
            </thead>
            <tbody>
              {list.map((p) => (
                <Row key={p.id} product={p} expanded={open === p.id} toggle={() => setOpen(open === p.id ? null : p.id)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function Row({ product: p, expanded, toggle }: { product: Product; expanded: boolean; toggle: () => void }) {
  const sealed = p.holdings.filter((h) => h.state === "sealed").length;
  const opened = p.holdings.length - sealed;
  return (
    <>
      <tr className={`click ${expanded ? "sel" : ""}`} onClick={toggle}>
        <td>
          {p.name} {p.lang !== "EN" && <span className="tag">{p.lang}</span>}
        </td>
        <td className="right">
          <Money cents={p.priceCents} />
        </td>
        <td className="right hide-s">{p.contents.length ? <Money cents={p.contentsCents} /> : <span className="num faint">—</span>}</td>
        <td className="right num">{p.holdings.length === 0 ? <span className="faint">—</span> : `${sealed} scellé${sealed > 1 ? "s" : ""}${opened ? ` · ${opened} ouvert${opened > 1 ? "s" : ""}` : ""}`}</td>
      </tr>
      {expanded && (
        <tr>
          <td colSpan={4} style={{ background: "var(--surface)" }}>
            <Detail product={p} />
          </td>
        </tr>
      )}
    </>
  );
}

function Detail({ product: p }: { product: Product }) {
  const { toast, select } = useShell();
  const fail = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const acquire = useWrite((how: "sealed" | "opened" | "cards") => api.acquire(p.id, how !== "sealed", how === "cards"));
  const openIt = useWrite(({ id, cards }: { id: number; cards: boolean }) => api.open(id, cards));
  const [leaving, setLeaving] = useState<number | null>(null); // the opened copy about to be taken off
  const remove = useWrite(api.removeHolding);
  const save = useWrite((u: { lang: Lang; manualCents: number | null; contents?: { key: string; finish: string; qty: number }[] }) => api.saveProduct(p.id, u));
  const [lang, setLang] = useState<Lang>(p.lang);
  const [manual, setManual] = useState(p.manualCents === null ? "" : (p.manualCents / 100).toFixed(2));
  const [text, setText] = useState(p.contents.map((c) => `${c.key} ${c.finish} ${c.qty}`).join("\n"));
  const gap = p.priceCents !== null && p.contents.length ? p.priceCents - p.contentsCents : null;

  const saveAll = () => {
    const contents = text
      .split("\n")
      .map((l) => l.trim().toLowerCase())
      .filter(Boolean)
      .map((l) => {
        const [key, a, b] = l.split(/\s+/);
        const finish = a === "foil" || a === "f" ? "foil" : a === "normal" || a === "n" ? "normal" : "";
        const qty = parseInt((finish ? b : a) ?? "1", 10) || 1;
        return { key, finish, qty };
      });
    const m = manual.trim().replace(",", ".");
    const manualCents = m === "" ? null : Math.round(parseFloat(m) * 100);
    if (manualCents !== null && !Number.isFinite(manualCents)) return toast("Cote invalide");
    save.mutate({ lang, manualCents, contents }, { onSuccess: () => toast("Produit enregistré."), onError: fail });
  };

  return (
    <div style={{ display: "grid", gap: 14, padding: "8px 0" }}>
      <div className="row wrap">
        {p.market && (
          <a className="btn market" href={`https://www.cardmarket.com/fr/Riftbound/Products?idProduct=${p.market}`} target="_blank" rel="noreferrer" title="Ouvrir la page de ce coffret sur Cardmarket, dans un nouvel onglet">
            Voir sur Cardmarket
          </a>
        )}
        <button className="btn primary" onClick={() => acquire.mutate("sealed", { onSuccess: () => toast("Exemplaire scellé ajouté."), onError: fail })}>
          + Scellé
        </button>
        <button
          className="btn"
          title="Un coffret ouvert par le passé : ses cartes sont déjà dans la collection, rien n'y est ajouté"
          onClick={() => acquire.mutate("opened", { onSuccess: () => toast("Coffret ouvert ajouté. Aucune carte n'a été ajoutée à la collection."), onError: fail })}
        >
          + Déjà ouvert
        </button>
        {p.contents.length > 0 && (
          <button className="btn" onClick={() => acquire.mutate("cards", { onSuccess: () => toast("Coffret ajouté : ses cartes sont entrées dans la collection."), onError: fail })}>
            + Ouvert, en entrant ses cartes
          </button>
        )}
        {gap !== null && (
          <span className="muted">
            Ouvrir coûte <Money cents={gap} /> : scellé <Money cents={p.priceCents} />, cartes <Money cents={p.contentsCents} />.
          </span>
        )}
      </div>

      {p.holdings.length > 0 && (
        <table className="table" style={{ maxWidth: 620 }}>
          <tbody>
            {p.holdings.map((h) => (
              <tr key={h.id}>
                <td>{h.state === "sealed" ? "Scellé" : "Ouvert"}</td>
                <td className="num muted">
                  acquis le {shortDay(h.acquiredOn)}
                  {h.openedOn ? ` · ouvert le ${shortDay(h.openedOn)}` : ""}
                </td>
                <td className="right">
                  <PaidField kind="holding" id={h.id} cents={h.paidCents} label={`Prix payé pour ${p.name}`} />
                </td>
                <td className="right">
                  <span className="row" style={{ justifyContent: "flex-end" }}>
                    {h.state === "sealed" &&
                      (p.contents.length > 0 ? (
                        <button className="btn small" onClick={() => openIt.mutate({ id: h.id, cards: true }, { onSuccess: (r) => toast(`Ouvert : ${r.added} carte(s) entrée(s).`), onError: fail })}>
                          Ouvrir
                        </button>
                      ) : (
                        <button
                          className="btn small"
                          title="Les cartes de ce produit ne sont pas connues : elles se saisissent à part (booster, scanner)"
                          onClick={() => openIt.mutate({ id: h.id, cards: false }, { onSuccess: () => toast("Marqué ouvert. Saisis ses cartes par le booster ou le scanner."), onError: fail })}
                        >
                          Marquer ouvert
                        </button>
                      ))}
                    {h.state === "opened" && leaving !== h.id ? (
                      <button className="btn ghost small danger" onClick={() => setLeaving(h.id)}>
                        Retirer
                      </button>
                    ) : (
                      <button
                        className="btn ghost small danger"
                        title={h.state === "opened" ? "Les cartes que son ouverture a fait entrer sortent de la collection" : ""}
                        onClick={() =>
                          remove.mutate(h.id, {
                            onSuccess: (r) => (setLeaving(null), toast(r.removed > 0 ? `Coffret retiré : ses ${r.removed} cartes sont sorties de la collection.` : h.state === "opened" ? "Coffret retiré. Il n'avait fait entrer aucune carte." : "Exemplaire retiré.")),
                            onError: (e) => toast(e instanceof ApiError && e.message.includes("stock") ? "Des cartes de ce coffret ne sont plus dans la collection : il ne peut pas être retiré tel quel." : e instanceof ApiError ? e.message : "Erreur"),
                          })
                        }
                      >
                        {h.state === "opened" ? "Retirer vraiment, avec ses cartes" : "Retirer"}
                      </button>
                    )}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <div style={{ display: "grid", gap: 8, maxWidth: 620 }}>
        <h2>Fiche du produit</h2>
        <div className="row wrap">
          <span className="muted">Langue des cartes</span>
          <LangSelect value={lang} onChange={setLang} />
          <span className="muted" style={{ marginLeft: 12 }}>
            Cote à la main
          </span>
          <input className="input num" style={{ width: 90 }} value={manual} onChange={(e) => setManual(e.target.value)} placeholder="€" inputMode="decimal" />
        </div>
        <label className="muted" style={{ fontSize: 12 }}>
          Cartes contenues, une par ligne : <span className="num">kda-001 foil 1</span>
        </label>
        <textarea className="input num" rows={Math.max(3, Math.min(10, text.split("\n").length + 1))} value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} />
        {p.contents.length > 0 && (
          <div className="row wrap muted" style={{ fontSize: 12 }}>
            {p.contents.map((c) => (
              <button key={c.key + c.finish} className="btn ghost small" onClick={() => select(c.key)}>
                {c.qty}× {code(c.set, c.number)} {c.name} ({FINISH_LABEL[c.finish]})
              </button>
            ))}
          </div>
        )}
        <div>
          <button className="btn" onClick={saveAll} disabled={save.isPending}>
            Enregistrer la fiche
          </button>
        </div>
      </div>
    </div>
  );
}
