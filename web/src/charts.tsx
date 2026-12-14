import { uiLang } from "./i18n";
import { useEffect, useRef } from "react";
import { AreaSeries, ColorType, LineSeries, LineStyle, createChart, type Time } from "lightweight-charts";
import { chartTimes } from "./format";

export interface Line {
  name: string;
  color: string;
  dashed?: boolean;
  /** day "YYYY-MM-DD", or a reading "YYYY-MM-DDTHH:MM" → value in display units (euros, or index points). */
  points: { day: string; value: number }[];
}

/** Points of a line for the chart; several readings on one day are placed at their hour. */
function series(line: Line) {
  const times = chartTimes(line.points.map((p) => p.day));
  return line.points.map((p, i) => ({ time: times[i] as Time, value: p.value }));
}

export const CHART_COLORS = ["#C89B3C", "#4A90D9", "#3FA66B", "#9B6BD6", "#E08A3C", "#D9483B", "#8A93A3"];

/** Price lines: thin grid, crosshair; a lone curve gets a soft fill. A missing day is joined, never invented. */
export function LineChart({ lines, className = "chart", unit = "€" }: { lines: Line[]; className?: string; unit?: string }) {
  const el = useRef<HTMLDivElement>(null);

  // One effect owns the chart and its series: removing the chart disposes of the series with it.
  useEffect(() => {
    if (!el.current) return;
    const c = createChart(el.current, {
      autoSize: true,
      layout: { background: { type: ColorType.Solid, color: "transparent" }, textColor: "#8A93A3", fontFamily: "JetBrains Mono, monospace", fontSize: 11, attributionLogo: false },
      grid: { vertLines: { color: "#1A1F29" }, horzLines: { color: "#1A1F29" } },
      rightPriceScale: { borderColor: "#232A36" },
      timeScale: { borderColor: "#232A36", fixLeftEdge: true, fixRightEdge: true, timeVisible: lines.some((l) => l.points.some((p) => p.day.length > 10)) },
      crosshair: { vertLine: { color: "#5B6473", labelBackgroundColor: "#232A36" }, horzLine: { color: "#5B6473", labelBackgroundColor: "#232A36" } },
      localization: { locale: uiLang === "en" ? "en-GB" : "fr-FR", priceFormatter: (p: number) => `${p.toLocaleString("fr-FR", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ${unit}`.trim() },
      // The wheel and a vertical swipe scroll the page, never the chart: a mouse or trackpad wheel nearly always
      // carries a little horizontal motion, which the chart would otherwise take, stopping the page under the cursor.
      handleScale: { mouseWheel: false },
      handleScroll: { mouseWheel: false, vertTouchDrag: false },
    });
    // A single curve is filled underneath, fading out: the value reads as a mass, not only a line.
    if (lines.length === 1) {
      const line = lines[0];
      const s = c.addSeries(AreaSeries, {
        lineColor: line.color,
        topColor: line.color + "55",
        bottomColor: line.color + "00",
        lineWidth: 2,
        priceLineVisible: false,
        pointMarkersVisible: line.points.length < 3,
      });
      s.setData(series(line));
    }
    for (const line of lines.length === 1 ? [] : lines) {
      const s = c.addSeries(LineSeries, {
        color: line.color,
        lineWidth: 2,
        lineStyle: line.dashed ? LineStyle.Dashed : LineStyle.Solid,
        title: lines.length > 1 ? line.name : "",
        priceLineVisible: false,
        lastValueVisible: lines.length <= 3,
        pointMarkersVisible: line.points.length < 3,
      });
      s.setData(series(line));
    }
    c.timeScale().fitContent();
    return () => c.remove();
  }, [lines, unit]);

  return <div ref={el} className={className} />;
}
