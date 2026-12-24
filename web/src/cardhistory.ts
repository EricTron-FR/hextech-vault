/** What the browser history does when the open card changes.
 * open: the card open now; next: the one asked for (null closes); own: the current step was added by opening `open`. */
export function cardStep(open: string | null, next: string | null, own: boolean): "push" | "replace" | "back" {
  if (next) return open ? "replace" : "push";
  return own ? "back" : "replace";
}

/** The mark left on the history step added by opening a card. */
export const CARD_MARK = "hvCard";
