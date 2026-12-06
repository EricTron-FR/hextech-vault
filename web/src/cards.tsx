import { Fragment, useState, type ReactNode } from "react";
import { ApiError, api, useWrite, type Card } from "./api";
import { cardValue, owned, ownedOf, refDelta, refPrice } from "./derive";
import { code, money } from "./format";
import { Delta, Domains, Money, Rarity, Thumb, useLang, useShell, useOrigin } from "./ui";

const STEP = 400;

/** Renders long lists in slices so that a phone never lays out 1 900 cards at once. */
function useSlice<T>(items: T[]): [T[], ReactNode] {
  const [limit, setLimit] = useState(STEP);
  const more =
    items.length > limit ? (
      <div className="row" style={{ justifyContent: "center", padding: 14 }}>
        <button className="btn" onClick={() => setLimit((l) => l + STEP)}>
          Afficher la suite ({items.length - limit} cartes)
        </button>
      </div>
    ) : null;
  return [items.length > limit ? items.slice(0, limit) : items, more];
}

/** The binder: every slot in order, owned cards in clear, missing ones faded. */
export function Binder({ cards, showSet = false }: { cards: Card[]; showSet?: boolean }) {
  const { selected, select, toast } = useShell();
  const [lang] = useLang();
  const [origin] = useOrigin();
  const add = useWrite(api.move);
  const [shown, more] = useSlice(cards);
  return (
    <>
      <div className="binder" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(104px, 1fr))" }}>
        {shown.map((c) => {
          const n = owned(c);
          return (
            <div key={c.key} className={`tile ${n === 0 ? "missing" : ""} ${selected === c.key ? "sel" : ""}`} onClick={() => select(c.key)} role="button" tabIndex={0} onKeyDown={(e) => e.key === "Enter" && select(c.key)}>
              <Thumb card={c} />
              <button
                className="plus"
                aria-label={`Ajouter ${c.name}`}
                title={`+1 (${lang})`}
                onClick={(e) => {
                  e.stopPropagation();
                  add.mutate({ key: c.key, lang, qty: 1, origin }, { onError: (err) => toast(err instanceof ApiError ? err.message : "Erreur") });
                }}
              >
                +
              </button>
              {n > 0 && <span className="copies num">{n}</span>}
              <div className="foot">
                <span className="num">{showSet ? code(c.set, c.number) : c.number}</span>
                <span className="num price">{money(refPrice(c))}</span>
              </div>
            </div>
          );
        })}
      </div>
      {more}
    </>
  );
}

/** The dense table. With groupBySet, one sub-total line per set. */
export function CardTable({ cards, groupBySet = false, showSet = true }: { cards: Card[]; groupBySet?: boolean; showSet?: boolean }) {
  const { selected, select } = useShell();
  const [shown, more] = useSlice(cards);
  const groups = new Map<string, { n: number; value: number }>();
  if (groupBySet) {
    for (const c of cards) {
      const g = groups.get(c.set) ?? { n: 0, value: 0 };
      g.n += owned(c);
      g.value += cardValue(c);
      groups.set(c.set, g);
    }
  }
  let last = "";
  return (
    <>
      <div className="scroll-x">
        <table className="table">
          <thead>
            <tr>
              <th>N°</th>
              <th>Nom</th>
              <th className="hide-s">Domaine</th>
              <th className="hide-s">Rareté</th>
              <th className="right">Non-foil</th>
              <th className="right">Foil</th>
              <th className="right">Cote</th>
              <th className="right hide-s">Variation</th>
              <th className="right">Valeur</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((c) => {
              const header = groupBySet && c.set !== last;
              last = c.set;
              const qty = (finish: string) => {
                const f = c.finishes.find((x) => x.finish === finish);
                return f ? ownedOf(f) : null;
              };
              const cell = (n: number | null) => (n === null ? <span className="faint">·</span> : n === 0 ? <span className="faint">0</span> : n);
              const g = groups.get(c.set);
              return (
                <Fragment key={c.key}>
                  {header && g && (
                    <tr className="group">
                      <td colSpan={4}>
                        <strong>{c.set}</strong>
                      </td>
                      <td colSpan={2} className="right num">
                        {g.n} ex.
                      </td>
                      <td colSpan={3} className="right">
                        <Money cents={g.value} />
                      </td>
                    </tr>
                  )}
                  <tr className={`click ${owned(c) === 0 ? "dim" : ""} ${selected === c.key ? "sel" : ""}`} onClick={() => select(c.key)}>
                    <td className="num">{showSet ? code(c.set, c.number) : c.number}</td>
                    <td className="ellipsis" style={{ maxWidth: 260 }}>
                      {c.name}
                      {c.variant !== "Standard" && c.variant ? <span className="tag" style={{ marginLeft: 6 }}>{c.variant}</span> : null}
                    </td>
                    <td className="hide-s">
                      <Domains list={c.domains} />
                    </td>
                    <td className="hide-s">
                      <span className="row" style={{ gap: 6 }}>
                        <Rarity value={c.rarity} />
                        <span className="muted">{c.rarity}</span>
                      </span>
                    </td>
                    <td className="right num">{cell(qty("normal"))}</td>
                    <td className="right num">{cell(qty("foil"))}</td>
                    <td className="right">
                      <Money cents={refPrice(c)} />
                    </td>
                    <td className="right hide-s">{refDelta(c) ? <Delta cents={refDelta(c)} /> : <span className="num faint">—</span>}</td>
                    <td className="right">{owned(c) > 0 ? <Money cents={cardValue(c)} /> : <span className="num faint">—</span>}</td>
                  </tr>
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </div>
      {more}
    </>
  );
}
