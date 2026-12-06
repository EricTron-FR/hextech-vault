import { call } from "./api";

/** Lists being built are mirrored on the Raspberry: a browser that clears its storage loses nothing. */
export type DraftName = "scan" | "booster" | "tradeGive" | "tradeGet";

export function pushDraft(name: DraftName, value: unknown): void {
  // Best effort: the copy on the device is the one being worked on.
  void call("PUT", `/api/drafts/${name}`, value).catch(() => {});
}

export const pullDraft = <T,>(name: DraftName): Promise<T | null> =>
  call<{ value: T | null }>("GET", `/api/drafts/${name}`)
    .then((r) => r.value)
    .catch(() => null);

// ---- leaving a screen with work in progress

let pending = 0;
/** The scanner says how many cards wait in its list; the menu asks before leaving it. */
export const setPending = (n: number) => void (pending = n);
export const getPending = () => pending;
