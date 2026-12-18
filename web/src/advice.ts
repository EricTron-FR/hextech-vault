// What the page of advice computes on its own: the time left and the tab asked for.

export type AdviceTab = "acheter" | "vendre" | "bilan";

/** Whole months from today to the rotation day, 0 once it is past. */
export function monthsLeft(rotatesOn: string, today: string): number {
  const [y1, m1, d1] = today.split("-").map(Number);
  const [y2, m2, d2] = rotatesOn.split("-").map(Number);
  let m = (y2 - y1) * 12 + (m2 - m1);
  if (d2 < d1) m--;
  return Math.max(0, m);
}

/** The tab named in the address (?onglet=vendre, from a notification), « acheter » otherwise. */
export function tabFromQuery(search: string): AdviceTab {
  const t = new URLSearchParams(search).get("onglet");
  return t === "vendre" || t === "bilan" ? t : "acheter";
}
