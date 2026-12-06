import { useDeferredValue, useMemo, useState } from "react";
import { Binder, CardTable } from "../cards";
import { useCards } from "../data";
import { cardValue, matches, owned } from "../derive";
import { FilterBar, NO_FILTER, passes } from "../filters";
import { sortCards, type SortMode } from "../picks";
import { LANGS, type Lang } from "../api";
import { Loading, Money, Seg, usePref } from "../ui";

/** The cross-set view: search and filters over the whole catalogue, grouped by set. */
export function Collection() {
  const { cards, isLoading, error } = useCards();
  const [view, setView] = usePref<"grid" | "table">("collectionView", "table");
  // Each visit starts on what is owned: the whole catalogue is one tap away, never the remembered default.
  const [scope, setScope] = useState<"owned" | "all">("owned");
  const [query, setQuery] = useState("");
  const [filters, setFilters] = useState(NO_FILTER);
  const [finish, setFinish] = useState<"" | "normal" | "foil">("");
  const [lang, setLang] = useState<"" | Lang>("");
  const [sort, setSort] = useState<SortMode>("number");
  const q = useDeferredValue(query);

  const list = useMemo(
    () =>
      sortCards(
        cards.filter(
          (c) =>
            (scope === "all" || owned(c) > 0) &&
            passes(c, filters) &&
            // Finish and language are about the copies held: "foil" = at least one foil copy is owned.
            (!finish && !lang ? true : c.finishes.some((f) => (!finish || f.finish === finish) && (lang ? (f.own[lang] ?? 0) > 0 : LANGS.some((l) => (f.own[l] ?? 0) > 0)))) &&
            matches(c, q),
        ),
        sort,
      ),
    [cards, scope, filters, finish, lang, sort, q],
  );
  if (isLoading || error) return <div className="page"><Loading error={error} /></div>;
  const copies = list.reduce((n, c) => n + owned(c), 0);
  const value = list.reduce((n, c) => n + cardValue(c), 0);

  return (
    <div className="page">
      <div className="head">
        <h1>Collection</h1>
        <Seg value={scope} onChange={setScope} options={[["owned", "Possédées"], ["all", "Tout le catalogue"]]} />
        <Seg value={view} onChange={setView} options={[["table", "Tableau"], ["grid", "Grille"]]} />
      </div>
      <div className="row wrap" style={{ marginBottom: 10 }}>
        <input className="input grow" style={{ minWidth: 180 }} placeholder="Rechercher : nom, OGN-027, rareté…" value={query} onChange={(e) => setQuery(e.target.value)} type="search" />
        <FilterBar cards={cards} value={filters} onChange={setFilters} />
        <select className={`input ${finish ? "on" : ""}`} value={finish} onChange={(e) => setFinish(e.target.value as typeof finish)} aria-label="Finition possédée">
          <option value="">Finition</option>
          <option value="normal">Non-foil</option>
          <option value="foil">Foil</option>
        </select>
        <select className={`input ${lang ? "on" : ""}`} value={lang} onChange={(e) => setLang(e.target.value as typeof lang)} aria-label="Langue possédée">
          <option value="">Langue</option>
          {LANGS.map((l) => (
            <option key={l}>{l}</option>
          ))}
        </select>
        <select className={`input ${sort !== "number" ? "on" : ""}`} value={sort} onChange={(e) => setSort(e.target.value as SortMode)} aria-label="Ordre des cartes">
          <option value="number">Par set et numéro</option>
          <option value="value">Par valeur possédée</option>
          <option value="priceDown">Cote : plus chères d'abord</option>
          <option value="priceUp">Cote : moins chères d'abord</option>
        </select>
      </div>
      <div className="stats">
        <div className="stat">
          <span className="label">Cartes</span>
          <span className="num">{list.length}</span>
        </div>
        <div className="stat">
          <span className="label">Exemplaires</span>
          <span className="num">{copies}</span>
        </div>
        <div className="stat">
          <span className="label">Valeur</span>
          <Money cents={value} />
        </div>
      </div>
      {list.length === 0 ? (
        <p className="empty">{scope === "owned" && !query && !filters.set ? "Aucune carte possédée pour l'instant." : "Aucune carte ne correspond."}</p>
      ) : view === "grid" ? (
        <Binder cards={list} showSet />
      ) : (
        <CardTable cards={list} groupBySet={sort === "number"} />
      )}
    </div>
  );
}
