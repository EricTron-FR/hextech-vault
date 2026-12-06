import { useMemo, useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { call, useHistory, useSets, useSummary, type Point } from "../api";
import { CHART_COLORS, LineChart, type Line } from "../charts";
import { money, pct, shortDay } from "../format";
import { Loading, Seg } from "../ui";
import { Extremes, Movers, StatLine } from "./Dashboard";

type Period = "30" | "90" | "365" | "all";
type Mode = "value" | "perf";

/** Performance of the market alone, base 100: each day compounds market effect over the value before it. */
export function performance(points: Point[]): { day: string; value: number }[] {
  let index = 100;
  return points.map((p, i) => {
    const before = p.owned - p.market - p.flow;
    if (i > 0 && before > 0) index *= 1 + p.market / before;
    return { day: p.day, value: index };
  });
}

function indexLine(points: Point[]): { day: string; value: number }[] {
  const first = points.find((p) => p.fullset > 0)?.fullset;
  if (!first) return [];
  return points.filter((p) => p.fullset > 0).map((p) => ({ day: p.day, value: (p.fullset / first) * 100 }));
}

export function Market() {
  const summary = useSummary();
  const history = useHistory("all");
  const sets = useSets();
  const [period, setPeriod] = useState<Period>("90");
  const [mode, setMode] = useState<Mode>("value");
  const [shown, setShown] = useState<string[]>([]);
  const cut = <T,>(list: T[]) => (period === "all" ? list : list.slice(-Number(period)));
  const main = (sets.data ?? []).filter((s) => s.baseSize && !s.hidden);

  const indexes = useQueries({
    queries: shown.map((code) => ({ queryKey: ["history", code], queryFn: () => call<Point[]>("GET", `/api/market/history?scope=${code}`) })),
  });

  const lines = useMemo<Line[]>(() => {
    const pts = cut(history.data ?? []);
    if (mode === "value") return [{ name: "Valeur", color: CHART_COLORS[0], points: pts.map((p) => ({ day: p.day, value: p.owned / 100 })) }];
    const out: Line[] = [{ name: "Ma collection", color: CHART_COLORS[0], points: performance(pts) }];
    shown.forEach((code, i) => {
      const data = indexes[i]?.data;
      if (data) out.push({ name: code, color: CHART_COLORS[(i % (CHART_COLORS.length - 1)) + 1], dashed: true, points: indexLine(cut(data)) });
    });
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [history.data, mode, period, shown.join(","), indexes.map((q) => q.dataUpdatedAt).join(",")]);

  if (!summary.data || !history.data) return <div className="page"><Loading error={summary.error ?? history.error} /></div>;
  const s = summary.data;
  const days = history.data.length;

  // Thirty days when the history is that old; otherwise since its first reading, and said so.
  const month = new Date(new Date(s.day).getTime() - 30 * 86400000).toISOString().slice(0, 10);
  const span30 = !s.since30 || s.since30 <= month ? "sur 30 jours" : `depuis le ${shortDay(s.since30)}`;

  return (
    <div className="page">
      <div className="head">
        <h1>Cours</h1>
        <Seg value={mode} onChange={setMode} options={[["value", "Valeur brute"], ["perf", "Performance de marché"]]} />
        <Seg value={period} onChange={setPeriod} options={[["30", "30 j"], ["90", "90 j"], ["365", "1 an"], ["all", "Tout"]]} />
      </div>
      <StatLine />

      {mode === "perf" && (
        <div className="row wrap" style={{ marginBottom: 10 }}>
          <span className="muted">Indices de set (base 100) :</span>
          {main.map((x) => (
            <button
              key={x.code}
              className={`btn small ${shown.includes(x.code) ? "primary" : ""}`}
              onClick={() => setShown((l) => (l.includes(x.code) ? l.filter((c) => c !== x.code) : [...l, x.code]))}
            >
              {x.code}
            </button>
          ))}
        </div>
      )}
      {days < 2 ? (
        <p className="muted" style={{ margin: "4px 0 18px" }}>
          {days === 0 ? "Aucun relevé." : "Un seul jour de relevé pour l'instant."} La courbe se construit jour après jour : le relevé tourne chaque matin à 6 h.
        </p>
      ) : (
        <div style={{ marginBottom: 6 }}>
          <LineChart lines={lines} className="chart tall" unit={mode === "value" ? "€" : ""} />
        </div>
      )}
      <p className="muted" style={{ fontSize: 12, margin: "0 0 16px" }}>
        {mode === "value"
          ? "Valeur brute : elle monte aussi quand tu ajoutes des cartes."
          : "Performance de marché : seul l'effet des prix, sans l'effet de tes ajouts. Base 100 au début de la période."}{" "}
        Aujourd'hui : marché <span className="num">{money(s.market1)}</span>, ajouts et retraits <span className="num">{money(s.flow1)}</span>.
      </p>

      <div className="grid2">
        <Movers title="Hausses du jour, en euros" list={s.up} />
        <Movers title="Baisses du jour, en euros" list={s.down} />
        {s.since30 && (
          <>
            <Movers title={`Hausses ${span30}, en euros`} list={s.up30} />
            <Movers title={`Baisses ${span30}, en euros`} list={s.down30} />
          </>
        )}
        <Extremes title="Plus hauts atteints cette semaine" list={s.highs} />
        <Extremes title="Plus bas atteints cette semaine" list={s.lows} />
      </div>

      <p className="muted" style={{ marginTop: 14, fontSize: 12 }}>
        {s.totalCents > 0 && s.nonEnglishCents > 0 && (
          <>
            <span className="num">{pct(s.nonEnglishCents / s.totalCents).replace("+", "")}</span> de la valeur vient de cartes françaises ou chinoises, cotées au prix de la version anglaise.{" "}
          </>
        )}
        {s.sealedCents > 0 && (
          <>
            Produits scellés : <span className="num">{money(s.sealedCents)}</span>.{" "}
          </>
        )}
        {s.unpriced > 0 && (
          <>
            <span className="num">{s.unpriced}</span> finition(s) sans cote, comptées pour zéro.
          </>
        )}
      </p>
    </div>
  );
}
