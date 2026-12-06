import { useCards } from "./data";
import { byNumber, ownedOf } from "./derive";
import { code } from "./format";
import { FINISH_LABEL, useShell } from "./ui";

/** The owned finishes that have no price, hence count for nothing: each opens its card, where a price can be typed. */
export function Unpriced() {
  const { cards } = useCards();
  const { select } = useShell();
  const list = [...cards].sort(byNumber).flatMap((c) => c.finishes.filter((f) => ownedOf(f) > 0 && f.price === null).map((f) => ({ c, f })));
  if (list.length === 0) return null;
  return (
    <section className="block" style={{ marginTop: 14 }}>
      <h2>
        {list.length === 1 ? "1 finition possédée sans cote" : `${list.length} finitions possédées sans cote`}
        <span className="muted" style={{ fontWeight: 400 }}>comptées pour zéro</span>
      </h2>
      <table className="table">
        <tbody>
          {list.map(({ c, f }) => (
            <tr key={f.id} className="click" onClick={() => select(c.key)}>
              <td className="num" style={{ width: 90 }}>
                {code(c.set, c.number)}
              </td>
              <td className="ellipsis" style={{ maxWidth: 240 }}>
                {c.name}
              </td>
              <td className="muted">{FINISH_LABEL[f.finish]}</td>
              <td className="num right muted">×{ownedOf(f)}</td>
              <td className="right muted hide-s">Saisir une cote</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
