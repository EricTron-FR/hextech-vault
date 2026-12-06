import { uiLang } from "./i18n";
const eur = new Intl.NumberFormat("fr-FR", { style: "currency", currency: "EUR" });
const pctFmt = new Intl.NumberFormat("fr-FR", { style: "percent", minimumFractionDigits: 1, maximumFractionDigits: 1, signDisplay: "exceptZero" });

/** 12345 → "123,45 €"; null → "—". */
export function money(cents: number | null | undefined): string {
  if (cents === null || cents === undefined) return "—";
  return eur.format(cents / 100);
}

/** Signed amount: 1234 → "+12,34 €", -50 → "−0,50 €", 0 → "0,00 €". */
export function signed(cents: number): string {
  if (cents === 0) return eur.format(0);
  return (cents > 0 ? "+" : "−") + eur.format(Math.abs(cents) / 100);
}

export function pct(ratio: number): string {
  return pctFmt.format(ratio).replace("-", "−");
}

/** "2026-12-05" → "5 déc." (and the year when it is not the current one). */
export function shortDay(day: string, today = new Date()): string {
  if (!day) return "—";
  const [y, m, d] = day.slice(0, 10).split("-").map(Number);
  const months =
    uiLang === "en"
      ? ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
      : ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];
  const base = `${d} ${months[m - 1]}`;
  return y === today.getFullYear() ? base : `${base} ${y}`;
}

export function trend(n: number): "up" | "down" | "flat" {
  return n > 0 ? "up" : n < 0 ? "down" : "flat";
}

/** "OGN-027" as the app writes a collector number. */
export function code(set: string, number: string): string {
  return `${set}-${number}`;
}

/** Euros typed by hand ("12,50") in cents. Empty = null; anything else that is not a positive amount = NaN. */
export function parseEuros(text: string): number | null {
  const t = text.trim().replace(",", ".").replace(/\s|€/g, "");
  if (t === "") return null;
  const n = Math.round(parseFloat(t) * 100);
  return /^\d*\.?\d*$/.test(t) && n > 0 ? n : NaN;
}

/** A reading of prices: its day, and the hour its file came out when it is known ("2026-12-05T21:14"). */
export function reading(key: string, today = new Date()): string {
  const day = shortDay(key, today);
  if (key.length <= 10) return day;
  const [h, min] = key.slice(11).split(":");
  return uiLang === "en" ? `${day}, ${h}:${min}` : `${day} à ${Number(h)} h ${min}`;
}

/**
 * Times for a curve: plain days as they are, or, as soon as one point carries an hour, seconds
 * for all of them (the hour of Paris is kept as written, so the axis shows it unchanged).
 */
export function chartTimes(keys: string[]): (string | number)[] {
  if (keys.every((k) => k.length <= 10)) return keys;
  return keys.map((k) => {
    const [y, m, d] = k.slice(0, 10).split("-").map(Number);
    const [h, min] = k.length > 10 ? k.slice(11).split(":").map(Number) : [0, 0];
    return Date.UTC(y, m - 1, d, h, min) / 1000;
  });
}
