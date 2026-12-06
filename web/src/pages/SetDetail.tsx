import { useMemo, useState } from "react";
import { copyText } from "../copy";
import { Link, useParams } from "react-router-dom";
import { ApiError, api, call, useSets, useWrite, type Movement } from "../api";
import { Binder, CardTable } from "../cards";
import { useCards } from "../data";
import { byNumber, missingText, owned } from "../derive";
import { FilterBar, NO_FILTER, passes } from "../filters";
import { code as cardCode, money, parseEuros } from "../format";
import { budgetPick, cardmarketText, sortCards, type SortMode } from "../picks";
import { LangSelect, Loading, Money, Seg, useLang, usePref, useShell } from "../ui";
import { SetMap } from "../setmap";
import { completion } from "./Sets";
import { regional } from "./Wishlist";

type Filter = "all" | "owned" | "missing";

export function SetDetail() {
  const code = (useParams().code ?? "").toUpperCase();
  const sets = useSets();
  const { bySet, isLoading, error } = useCards();
  const { toast } = useShell();
  const [view, setView] = usePref<"binder" | "table">("setView", "binder");
  const [filter, setFilter] = useState<Filter>("all");
  const [filling, setFilling] = useState(false);
  const [promos, setPromos] = useState(false);
  const [sort, setSort] = useState<SortMode>("number");
  const [filters, setFilters] = useState(NO_FILTER);
  const [budgetText, setBudgetText] = useState("");
  const [lang, setLang] = useLang();
  const fill = useWrite(() => api.fill(code, lang));
  const undo = useWrite(api.undo);
  const hide = useWrite((hidden: boolean) => api.hideSet(code, hidden));

  const set = sets.data?.find((s) => s.code === code);
  const cards = useMemo(() => [...(bySet.get(code) ?? [])].sort(byNumber), [bySet, code]);
  const keep = (list: typeof cards) => sortCards(list.filter((c) => (filter === "all" || (filter === "owned") === owned(c) > 0) && passes(c, filters)), sort);
  const budgetCents = parseEuros(budgetText);
  const budget = useMemo(() => (budgetCents && budgetCents > 0 ? budgetPick(cards, budgetCents) : null), [cards, budgetCents]);
  const base = keep(cards.filter((c) => c.base));
  // The promos of Chinese tournaments come by the dozen: shown when owned, or when asked for.
  const allExtra = keep(cards.filter((c) => !c.base));
  const extra = promos ? allExtra : allExtra.filter((c) => !regional(c) || owned(c) > 0);
  const hiddenPromos = allExtra.length - extra.length;

  if (isLoading || sets.isLoading) return <div className="page"><Loading /></div>;
  if (!set) return <div className="page"><Loading error={error ?? sets.error ?? new Error(`Set ${code} inconnu.`)} /></div>;
  const c = completion(set);
  const missing = set.baseSize ? set.baseSize - set.baseOwned : 0;

  const copyMissing = async () => {
    const text = missingText(cards);
    if (!text) return toast("Aucune carte de base manquante.");
    if (await copyText(text)) toast(`${text.split("\n").length} manquantes copiées.`);
    else toast("Copie refusée par le navigateur.");
  };

  const copyTo = async (text: string, said: string) => {
    if (await copyText(text)) toast(said);
    else toast("Copie refusée par le navigateur.");
  };
  // For a Cardmarket wants list: names only, Cardmarket asks for the printing.
  const copyMissingCm = () => {
    const lines = cards.filter((c) => c.base && owned(c) === 0).map((c) => ({ qty: 1, name: c.name }));
    if (lines.length === 0) return toast("Aucune carte de base manquante.");
    copyTo(cardmarketText(lines), `${lines.length} manquantes copiées au format Cardmarket.`);
  };

  const copyBudget = async () => {
    const text = (budget?.picked ?? []).map((c) => `${cardCode(c.set, c.number)} ${c.name}`).join("\n");
    if (await copyText(text)) toast(`${budget!.picked.length} cartes copiées.`);
    else toast("Copie refusée par le navigateur.");
  };

  const doFill = () =>
    fill.mutate(undefined, {
      onSuccess: (r) => {
        setFilling(false);
        if (r.added === 0) return toast("Le set de base est déjà complet : rien à ajouter.");
        toast(`${r.added} cartes ajoutées (${lang}).`, {
          label: "Annuler",
          // Undoing any line of the batch undoes the whole batch.
          run: async () => {
            const lines = await call<Movement[]>("GET", "/api/movements?limit=1").catch(() => []);
            if (lines[0]?.batch === r.batch) undo.mutate(lines[0].id, { onSuccess: () => toast("Ajout annulé.") });
            else toast("D'autres saisies ont suivi : annule depuis le journal.");
          },
        });
      },
      onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur"),
    });

  const View = view === "binder" ? Binder : CardTable;
  return (
    <div className="page">
      <div className="head">
        <h1>
          <Link to="/sets" className="muted">
            Sets
          </Link>{" "}
          / <span className="num">{set.code}</span> {set.name}
        </h1>
        <Seg value={filter} onChange={setFilter} options={[["all", "Tout"], ["owned", "Possédées"], ["missing", "Manquantes"]]} />
        <Seg value={view} onChange={setView} options={[["binder", "Classeur"], ["table", "Tableau"]]} />
      </div>

      <div className="stats">
        <div className="stat">
          <span className="label">{set.baseSize ? "Set de base" : "Cartes"}</span>
          <span className="num">{c.label}</span>
          {set.baseSize && missing === 0 ? <span className="tag gold">complet</span> : null}
        </div>
        {set.baseSize ? (
          <div className="stat">
            <span className="label">Hors set</span>
            <span className="num">
              {set.extraOwned}/{set.extraTotal}
            </span>
          </div>
        ) : null}
        <div className="stat">
          <span className="label">Possédé</span>
          <Money cents={set.ownedCents} />
        </div>
        {set.baseSize ? (
          <>
            <div className="stat">
              <span className="label">Reste à payer</span>
              <Money cents={set.remainingCents} />
            </div>
            <div className="stat">
              <span className="label">Prix du full set</span>
              <Money cents={set.fullsetCents} />
            </div>
          </>
        ) : null}
      </div>

      {set.baseSize ? <SetMap cards={cards} /> : null}

      <div className="row wrap" style={{ marginBottom: 14 }}>
        {set.baseSize ? (
          filling ? (
            <>
              <span>
                Ajouter les <strong className="num">{missing}</strong> cartes de base manquantes, en
              </span>
              <LangSelect value={lang} onChange={setLang} />
              <button className="btn primary" onClick={doFill} disabled={fill.isPending}>
                Confirmer
              </button>
              <button className="btn ghost" onClick={() => setFilling(false)}>
                Annuler
              </button>
              <span className="muted" style={{ fontSize: 12 }}>
                Non-foil pour les communes et peu communes, foil à partir de rare.
              </span>
            </>
          ) : (
            <>
              <button className="btn primary" onClick={() => setFilling(true)} disabled={missing === 0}>
                Remplir le full set
              </button>
              <button className="btn" onClick={copyMissing} disabled={missing === 0}>
                Copier les manquantes
              </button>
              <button className="btn" onClick={copyMissingCm} disabled={missing === 0} title="Quantité et nom, une carte par ligne, à coller dans une liste d'envies Cardmarket">
                Pour Cardmarket
              </button>
            </>
          )
        ) : null}
        <span className="grow" />
        <button className="btn ghost" onClick={() => hide.mutate(!set.hidden)}>
          {set.hidden ? "Ne plus masquer ce set" : "Masquer ce set"}
        </button>
      </div>

      <div className="row wrap" style={{ marginBottom: 14 }}>
        <select className={`input ${sort !== "number" ? "on" : ""}`} value={sort} onChange={(e) => setSort(e.target.value as SortMode)} aria-label="Ordre des cartes">
          <option value="number">Par numéro</option>
          <option value="priceUp">Moins chères d'abord</option>
          <option value="priceDown">Plus chères d'abord</option>
        </select>
        <FilterBar cards={cards} value={filters} onChange={setFilters} hide={["set"]} />
        {set.baseSize && missing > 0 ? (
          <label className="row" style={{ gap: 6, marginLeft: "auto" }}>
            <span className="muted">Avec un budget de</span>
            <input className={`input num ${budget ? "on" : ""}`} style={{ width: 84, textAlign: "right" }} inputMode="decimal" placeholder="— €" value={budgetText} onChange={(e) => setBudgetText(e.target.value)} aria-label="Budget en euros pour compléter le set" />
          </label>
        ) : null}
      </div>

      {budget ? (
        <section>
          <div className="row wrap" style={{ marginBottom: 12 }}>
            <p style={{ margin: 0, maxWidth: "70ch" }}>
              {budget.picked.length === 0 ? (
                "Ce budget n'achète aucune des cartes manquantes."
              ) : (
                <>
                  <strong className="num">{budget.picked.length}</strong> manquantes pour <strong className="num">{money(budget.spent)}</strong>, les moins chères d'abord, au prix bas.{" "}
                  {budget.left > 0 ? <>Il en resterait <span className="num">{budget.left}</span> à trouver.</> : "Le set serait complet."}
                </>
              )}
            </p>
            <span className="grow" />
            <button className="btn" onClick={copyBudget} disabled={budget.picked.length === 0}>
              Copier ces cartes
            </button>
            <button className="btn" disabled={budget.picked.length === 0} onClick={() => copyTo(cardmarketText(budget.picked.map((c) => ({ qty: 1, name: c.name }))), `${budget.picked.length} cartes copiées au format Cardmarket.`)}>
              Pour Cardmarket
            </button>
            <button className="btn ghost" onClick={() => setBudgetText("")}>
              Retirer le budget
            </button>
          </div>
          {budget.picked.length > 0 && (
            <div className="lit">
              <View cards={budget.picked} showSet={false} />
            </div>
          )}
        </section>
      ) : set.baseSize ? (
        <>
          {base.length === 0 ? <p className="empty">Aucune carte de base pour ce filtre.</p> : <View cards={base} showSet={false} />}
          {allExtra.length > 0 && (
            <section style={{ marginTop: 26 }}>
              <div className="row wrap" style={{ marginBottom: 10 }}>
                <h2>
                  Hors set · <span className="num">{set.extraOwned}/{set.extraTotal}</span>
                </h2>
                <span className="muted">arts alternatifs, overnumbered, signées, promos : pas comptées dans le full set</span>
                {(hiddenPromos > 0 || promos) && (
                  <label className="row muted" style={{ gap: 6, marginLeft: "auto" }}>
                    <input type="checkbox" checked={promos} onChange={(e) => setPromos(e.target.checked)} />
                    Promos régionales{hiddenPromos > 0 && <> (<span className="num">{hiddenPromos}</span> masquées)</>}
                  </label>
                )}
              </div>
              {extra.length === 0 ? <p className="empty">Aucune carte hors set pour ce filtre.</p> : <View cards={extra} showSet={false} />}
            </section>
          )}
        </>
      ) : keep(cards).length === 0 ? (
        <p className="empty">Aucune carte pour ce filtre.</p>
      ) : (
        <View cards={keep(cards)} showSet={false} />
      )}
    </div>
  );
}
