import { useSyncExternalStore } from "react";
import type { Card } from "./api";

// Away from home the Raspberry cannot be reached: the service worker (public/sw.js) then answers
// with what the phone kept from the last visit, and marks those answers. This module remembers
// it, so that the app can say the data is kept data, and from when.

let since = "";
const listeners = new Set<() => void>();

const local = (d: Date) => {
  const two = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
};

/** Reads an answer of the API: kept data (and its age), or the Raspberry itself. */
export function noteAnswer(res: Response) {
  let next = "";
  if (res.headers.get("X-Offline")) {
    const at = new Date(res.headers.get("X-Fetched-At") ?? "");
    const key = Number.isNaN(at.getTime()) ? local(new Date()) : local(at);
    next = since && since < key ? since : key;
  }
  if (next !== since) {
    since = next;
    listeners.forEach((fn) => fn());
  }
}

/** "" when the Raspberry answers; otherwise the minute ("2026-12-05T22:04") of the oldest kept data shown. */
export const offlineSince = () => since;

export const useOffline = () =>
  useSyncExternalStore((fn) => {
    listeners.add(fn);
    return () => listeners.delete(fn);
  }, offlineSince);

/** The thumbnails to keep on the phone: those of the owned cards first, then the rest of the catalogue. */
export function warmList(cards: Card[]): string[] {
  const has = (c: Card) => c.finishes.some((f) => Object.values(f.own).some((n) => n));
  const urls = [...cards.filter(has), ...cards.filter((c) => !has(c))].map((c) => c.thumb).filter(Boolean);
  return [...new Set(urls)];
}

/** What every screen starts from: kept at each visit at home, even for the screens not opened that day. */
export const KEPT = [
  "/api/catalog", "/api/sets", "/api/market/summary", "/api/market/history?scope=all", "/api/movements?limit=12", "/api/movements?limit=500",
  "/api/products", "/api/wishes", "/api/profit", "/api/watches", "/api/binders", "/api/decks", "/api/texts", "/api/deck-versions", "/api/deck-plans", "/api/games", "/api/bans",
];

/** Starts the service worker (HTTPS only) and, once the catalogue is known, has it keep the thumbnails. */
export function startWorker() {
  if (!("serviceWorker" in navigator)) return;
  navigator.serviceWorker.register("/sw.js").catch(() => {});
}

export function keepPictures(cards: Card[]) {
  if (!("serviceWorker" in navigator) || since) return;
  navigator.serviceWorker.ready.then((reg) => reg.active?.postMessage({ type: "warm", urls: warmList(cards), data: KEPT })).catch(() => {});
}
