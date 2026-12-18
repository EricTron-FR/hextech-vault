import type { Texts } from "./cardtext";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { noteAnswer, offlineSince } from "./offline";

export type Lang = "EN" | "FR" | "ZH";
export const LANGS: Lang[] = ["EN", "FR", "ZH"];
export type FinishName = "normal" | "foil";

export interface Finish {
  id: number;
  finish: FinishName;
  price: number | null;
  low: number | null;
  prev: number | null;
  carried: boolean;
  suspect: boolean;
  linked: boolean;
  product?: number | null; // Cardmarket idProduct
  manual: number | null;
  own: Partial<Record<Lang, number>>;
}

export interface Card {
  key: string;
  set: string;
  number: string;
  n: number | null;
  name: string;
  type: string;
  supertype: string;
  rarity: string;
  domains: string[];
  energy: number | null;
  might: number | null;
  power: number | null;
  variant: string;
  base: boolean;
  baseFinish: FinishName | "";
  off: boolean;
  img: string;
  thumb: string;
  finishes: Finish[];
}

export interface Catalog {
  day: string;
  priceDay: string;
  prevDay: string;
  cards: Card[];
}

export interface SetRow {
  code: string;
  name: string;
  releasedOn: string;
  /** Day the set leaves Standard; "" = unknown, never advised. */
  rotatesOn: string;
  baseSize: number | null;
  hidden: boolean;
  baseOwned: number;
  total: number;
  ownedDistinct: number;
  extraOwned: number;
  extraTotal: number;
  ownedCents: number;
  remainingCents: number;
  fullsetCents: number;
  market1: number;
  market30: number;
  index: number[];
}

export interface Movement {
  id: number;
  key: string;
  set: string;
  number: string;
  name: string;
  finish: FinishName;
  lang: Lang;
  qty: number;
  day: string;
  createdAt: string;
  origin: string;
  note: string;
  batch: string;
  reverses: number | null;
  undone: boolean;
  priceCents: number | null;
  /** Paid for the whole line, when the owner said so. */
  paidCents: number | null;
  /** Bought to be sold again: followed by the advice to sell. */
  forResale: boolean;
  /** What a sale brought, for the whole line. */
  receivedCents: number | null;
}

/** One purchase whose price is known, next to what it is worth today. */
export interface ProfitLine {
  kind: "card" | "product";
  id: number;
  key: string;
  code: string;
  name: string;
  detail: string;
  qty: number;
  day: string;
  origin: string;
  paidCents: number;
  valueCents: number | null;
}
/** One sale, next to what the copies sold had cost (null: some had no price said). */
export interface SaleLine {
  id: number;
  key: string;
  code: string;
  name: string;
  detail: string;
  qty: number;
  day: string;
  receivedCents: number;
  costCents: number | null;
}
export interface ProfitData {
  /** Copies still held: paid for, and worth today. */
  paidCents: number;
  valueCents: number;
  unpriced: number;
  lines: ProfitLine[];
  /** Copies sold, over the sales whose cost is known: brought in, and what they had cost. */
  receivedCents: number;
  soldCostCents: number;
  unknownSales: number;
  sales: SaleLine[];
}

export interface Point {
  day: string;
  owned: number;
  remaining: number;
  fullset: number;
  market: number;
  flow: number;
  count: number;
}

export interface Mover {
  key: string;
  set: string;
  number: string;
  name: string;
  finish: FinishName;
  qty: number;
  price: number;
  prev: number;
  delta: number;
}

export interface Extreme {
  key: string;
  set: string;
  number: string;
  name: string;
  finish: FinishName;
  qty: number;
  price: number;
  day: string;
}

export interface Summary {
  day: string;
  priceDay: string;
  totalCents: number;
  sealedCents: number;
  count: number;
  market1: number;
  flow1: number;
  market7: number;
  market30: number;
  pct1: number;
  pct7: number;
  pct30: number;
  unpriced: number;
  nonEnglishCents: number;
  up: Mover[];
  down: Mover[];
  /** Same, against the quote of thirty days ago, or of the first reading (since30) when the history is shorter. */
  up30: Mover[];
  down30: Mover[];
  since30: string;
  highs: Extreme[];
  lows: Extreme[];
}

export interface QuotePoint {
  day: string;
  finish: FinishName;
  price: number;
  low: number | null;
  carried: boolean;
  suspect: boolean;
}

export interface ProductContent {
  key: string;
  finish: FinishName;
  qty: number;
  name: string;
  set: string;
  number: string;
  priceCents: number | null;
}

export interface Product {
  id: number;
  name: string;
  lang: Lang;
  priceCents: number | null;
  manualCents: number | null;
  /** Cardmarket idProduct, when the box is one of its products. */
  market: number | null;
  contentsCents: number;
  contents: ProductContent[];
  holdings: { id: number; state: "sealed" | "opened"; acquiredOn: string; openedOn: string; paidCents: number | null }[];
}

export interface Wish {
  key: string;
  qty: number;
  reason: string;
  /** Price at or under which the owner is told; null = no alert. */
  maxCents: number | null;
  /** Price that was told, while the card stays at or under maxCents; null = nothing to tell. */
  alertCents: number | null;
  alertOn: string;
  alertSeen: boolean;
}

/** An owned card the owner wants to hear about when its quote reaches minCents: the time to sell. */
export interface Watch {
  key: string;
  minCents: number;
  alertCents: number | null;
  alertOn: string;
  alertSeen: boolean;
}

export interface Binder {
  id: number;
  name: string;
  /** Card keys, in pocket order. */
  cards: string[];
  /** Pockets across and down a page. */
  cols: number;
  rows: number;
}

export type Zone = "main" | "champion" | "runes" | "side" | "battlefield";
export interface DeckCard {
  key: string;
  zone: Zone;
  qty: number;
}
export interface Deck {
  id: number;
  name: string;
  legend: string;
  cards: DeckCard[];
  notes?: string;
  /** Card name → note. */
  cardNotes?: Record<string, string>;
}
export interface DeckVersion {
  id: number;
  deckId: number;
  savedAt: string;
  label: string;
  legend: string;
  cards: DeckCard[];
}
export interface Swap {
  name: string;
  qty: number;
}
export interface DeckPlan {
  deckId: number;
  opponent: string;
  ins: Swap[];
  outs: Swap[];
  note: string;
}
export interface Game {
  id: number;
  deckId: number | null;
  deckName: string;
  playedOn: string;
  opponent: string;
  wins: number;
  losses: number;
  first: "" | "me" | "them";
  event: string;
  note: string;
}

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}

export async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(method === "GET" ? (offlineSince() ? "Hors ligne : cette partie n'a pas été gardée sur le téléphone." : "La Raspberry ne répond pas.") : "La Raspberry ne répond pas : rien n'a été modifié.", 0);
  }
  if (method === "GET") noteAnswer(res);
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new ApiError(data?.error ?? `Erreur ${res.status}`, res.status);
  return data as T;
}

const get = <T,>(path: string) => () => call<T>("GET", path);

export const useCatalog = () => useQuery({ queryKey: ["catalog"], queryFn: get<Catalog>("/api/catalog") });
export const useTexts = () => useQuery({ queryKey: ["texts"], queryFn: get<Texts>("/api/texts"), staleTime: 6 * 3600 * 1000 });
export const useSets = () => useQuery({ queryKey: ["sets"], queryFn: get<SetRow[]>("/api/sets") });
export const useSummary = () => useQuery({ queryKey: ["summary"], queryFn: get<Summary>("/api/market/summary") });
export interface Rises {
  /** Day the comparison starts from; "" without any reading. */
  since: string;
  /** Per copy: delta, price and prev are for one card; qty is the copies held (0 for a card not owned). */
  list: Mover[];
}
export const useRises = (days: number, mine: boolean) =>
  useQuery({ queryKey: ["rises", days, mine], queryFn: get<Rises>(`/api/market/rises?days=${days}&mine=${mine ? 1 : 0}`), placeholderData: (prev) => prev });
export const useHistory = (scope: string) =>
  useQuery({ queryKey: ["history", scope], queryFn: get<Point[]>(`/api/market/history?scope=${encodeURIComponent(scope)}`) });
export const useMovements = (limit: number) =>
  useQuery({ queryKey: ["movements", limit], queryFn: get<Movement[]>(`/api/movements?limit=${limit}`), placeholderData: (prev) => prev });
export const useCardDetail = (key: string | null) =>
  useQuery({
    queryKey: ["card", key],
    enabled: !!key,
    queryFn: get<{ movements: Movement[]; history: QuotePoint[] }>(`/api/cards/${encodeURIComponent(key ?? "")}`),
  });
export const useProducts = () => useQuery({ queryKey: ["products"], queryFn: get<Product[]>("/api/products") });
export const useWishes = () => useQuery({ queryKey: ["wishes"], queryFn: get<Wish[]>("/api/wishes") });
export const useProfit = () => useQuery({ queryKey: ["profit"], queryFn: get<ProfitData>("/api/profit") });
export const useWatches = () => useQuery({ queryKey: ["watches"], queryFn: get<Watch[]>("/api/watches") });
export const useBinders = () => useQuery({ queryKey: ["binders"], queryFn: get<Binder[]>("/api/binders") });
export const useVersions = () => useQuery({ queryKey: ["deck-versions"], queryFn: get<DeckVersion[]>("/api/deck-versions") });
export const usePlans = () => useQuery({ queryKey: ["deck-plans"], queryFn: get<DeckPlan[]>("/api/deck-plans") });
export const useGames = () => useQuery({ queryKey: ["games"], queryFn: get<Game[]>("/api/games") });
export const useBans = () => useQuery({ queryKey: ["bans"], queryFn: get<Record<string, { since: string; reason: string }>>("/api/bans"), staleTime: 6 * 3600 * 1000 });
export interface AdviceReason {
  signal: string;
  text: string;
}
export interface AdviceItem {
  id: number;
  key: string;
  set: string;
  number: string;
  name: string;
  finish: string;
  kind: "buy" | "sell";
  startedOn: string;
  /** Trend and cheapest offer now, for one card. */
  price: number;
  low: number;
  /** Buy: the trend at which a resale covers the price and the fees. */
  breakeven: number;
  reasons: AdviceReason[];
  rotatesOn: string;
  /** Sell: copies held, paid for one, and the gain on one once the fees are paid. */
  held: number;
  paidPerCopy: number;
  netGain: number;
}
export interface AdviceOutcome extends AdviceItem {
  after: number;
  priceAfter: number;
  hit: boolean;
}
export interface AdviceRecord {
  after: number;
  total: number;
  hits: number;
  list: AdviceOutcome[];
}
export interface Fees {
  basisPoints: number;
  fixedCents: number;
}
export interface AdviceData {
  buy: AdviceItem[];
  sell: AdviceItem[];
  records: AdviceRecord[];
  /** First day with a reading, "" without; from fullFrom every signal has its 30 days. */
  firstReading: string;
  fullFrom: string;
  fees: Fees;
}
export const useAdvice = () => useQuery({ queryKey: ["advice"], queryFn: get<AdviceData>("/api/advice") });
export const useMetaFlags = () => useQuery({ queryKey: ["meta-flags"], queryFn: get<Record<string, string>>("/api/meta-flags") });
export const useDecks = () => useQuery({ queryKey: ["decks"], queryFn: get<Deck[]>("/api/decks") });

/** A write to the API; every screen re-reads afterwards, so no figure can go stale. */
export function useWrite<A, T = unknown>(fn: (arg: A) => Promise<T>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    // Not returned: the write is over as soon as the server answers, the screens re-read behind it.
    onSuccess: () => {
      void qc.invalidateQueries();
    },
  });
}

export const api = {
  move: (m: { key: string; finish?: string; lang?: Lang; qty: number; origin?: string; note?: string; paidCents?: number | null; receivedCents?: number | null }) =>
    call<Movement>("POST", "/api/movements", m),
  quick: (text: string, lang: Lang, origin: string) => call<Movement>("POST", "/api/quick", { text, lang, origin }),
  scan: async (jpeg: Blob) => {
    const res = await fetch("/api/scan", { method: "POST", body: jpeg }).catch(() => null);
    if (!res) throw new ApiError("La Raspberry ne répond pas.", 0);
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new ApiError(data?.error ?? `Erreur ${res.status}`, res.status);
    return data as { key: string; score: number }[];
  },
  cardImage: async (key: string, kind: "full" | "thumb", jpeg: Blob) => {
    const res = await fetch(`/api/cards/${encodeURIComponent(key)}/image?kind=${kind}`, { method: "PUT", body: jpeg }).catch(() => null);
    if (!res) throw new ApiError("La Raspberry ne répond pas.", 0);
    if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error ?? `Erreur ${res.status}`, res.status);
  },
  undo: (id: number) => call<Movement[]>("POST", `/api/movements/${id}/undo`),
  fill: (code: string, lang: Lang) => call<{ added: number; batch: string }>("POST", `/api/sets/${code}/fill`, { lang }),
  hideSet: (code: string, hidden: boolean) => call("PATCH", `/api/sets/${code}`, { hidden }),
  manual: (finishId: number, cents: number | null) => call("PUT", `/api/finishes/${finishId}/manual`, { cents }),
  createCard: (c: { set: string; number: string; name: string; rarity?: string; type?: string; finish: string; manualCents: number | null }) =>
    call<{ key: string }>("POST", "/api/cards", c),
  /** opened = already open; cards = enter the cards listed inside (false: they are in the collection already). */
  acquire: (productId: number, opened: boolean, cards = false) => call("POST", `/api/products/${productId}/holdings`, { opened, cards }),
  open: (holdingId: number, cards = true) => call<{ added: number }>("POST", `/api/product-holdings/${holdingId}/open`, { cards }),
  removeHolding: (holdingId: number) => call<{ removed: number }>("DELETE", `/api/product-holdings/${holdingId}`),
  saveProduct: (id: number, p: { lang: Lang; manualCents: number | null; contents?: { key: string; finish: string; qty: number }[] }) =>
    call("PUT", `/api/products/${id}`, p),
  wish: (key: string, qty: number, reason: string, maxCents: number | null = null) =>
    call("PUT", `/api/wishes/${encodeURIComponent(key)}`, { qty, reason, maxCents }),
  wishesSeen: () => call("POST", "/api/wishes/seen", {}),
  watch: (key: string, minCents: number | null) => call("PUT", `/api/watches/${encodeURIComponent(key)}`, { minCents }),
  paid: (kind: "movement" | "holding", id: number, cents: number | null) => call("PUT", `/api/purchases/${kind}/${id}`, { cents }),
  resale: (id: number, forResale: boolean) => call("PUT", `/api/purchases/movement/${id}/resale`, { forResale }),
  metaFlag: (key: string, note = "") => call("PUT", `/api/meta-flags/${encodeURIComponent(key)}`, { note }),
  unflag: (key: string) => call("DELETE", `/api/meta-flags/${encodeURIComponent(key)}`),
  rotation: (code: string, date: string | null) => call("PUT", `/api/sets/${code}/rotation`, { date }),
  fees: (f: Fees) => call("PUT", "/api/advice/fees", f),
  sold: (id: number, cents: number | null) => call("PUT", `/api/sales/${id}`, { cents }),
  watchesSeen: () => call("POST", "/api/watches/seen", {}),
  unwish: (key: string) => call("DELETE", `/api/wishes/${encodeURIComponent(key)}`),
  createDeck: (name: string) => call<{ id: number }>("POST", "/api/decks", { name, cards: [] }),
  saveDeck: (d: Deck) => call("PUT", `/api/decks/${d.id}`, d),
  pushInfo: () => call<{ key: string; devices: number }>("GET", "/api/push"),
  pushSubscribe: (sub: PushSubscriptionJSON) => call("POST", "/api/push/subscribe", sub),
  pushUnsubscribe: (endpoint: string) => call("POST", "/api/push/unsubscribe", { endpoint }),
  pushTest: () => call<{ sent: number }>("POST", "/api/push/test", {}),
  createBinder: (name: string) => call<{ id: number }>("POST", "/api/binders", { name }),
  saveBinder: (b: Binder) => call("PUT", `/api/binders/${b.id}`, b),
  deleteBinder: (id: number) => call("DELETE", `/api/binders/${id}`),
  deleteDeck: (id: number) => call("DELETE", `/api/decks/${id}`),
  copyDeck: (d: Deck, name: string) => call<{ id: number }>("POST", "/api/decks", { ...d, id: 0, name }),
  keepVersion: (deckId: number, label: string) => call<{ id: number }>("POST", `/api/decks/${deckId}/versions`, { label }),
  dropVersion: (id: number) => call("DELETE", `/api/deck-versions/${id}`),
  putPlan: (p: DeckPlan) => call("PUT", `/api/decks/${p.deckId}/plans`, p),
  dropPlan: (deckId: number, opponent: string) => call("DELETE", `/api/decks/${deckId}/plans?opponent=${encodeURIComponent(opponent)}`),
  addGame: (g: Omit<Game, "id" | "deckName">) => call<{ id: number }>("POST", "/api/games", g),
  saveGame: (g: Game) => call("PUT", `/api/games/${g.id}`, g),
  dropGame: (id: number) => call("DELETE", `/api/games/${id}`),
};
