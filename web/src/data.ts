import { useMemo } from "react";
import { useCatalog, type Card } from "./api";

/** The catalogue, indexed. One request feeds every screen. */
export function useCards() {
  const q = useCatalog();
  const index = useMemo(() => {
    const cards = q.data?.cards ?? [];
    const byKey = new Map<string, Card>();
    const bySet = new Map<string, Card[]>();
    for (const c of cards) {
      byKey.set(c.key, c);
      const list = bySet.get(c.set);
      if (list) list.push(c);
      else bySet.set(c.set, [c]);
    }
    return { cards, byKey, bySet };
  }, [q.data]);
  return { ...index, priceDay: q.data?.priceDay ?? "", isLoading: q.isLoading, error: q.error };
}
