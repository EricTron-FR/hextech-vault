/** Pockets per page: three by three, like the pages of a real binder. */
export const POCKETS = 9;

export const pageCount = (cards: number, size = POCKETS): number => Math.max(1, Math.ceil(cards / size));

/** The pockets of one page, in order; null = empty pocket. */
export function pocketsOf(keys: string[], page: number, size = POCKETS): (string | null)[] {
  return Array.from({ length: size }, (_, i) => keys[page * size + i] ?? null);
}

/** The list with one card moved by one pocket (-1 = towards the front). Unchanged at the ends. */
export function shift(keys: string[], key: string, by: -1 | 1): string[] {
  const i = keys.indexOf(key);
  const j = i + by;
  if (i < 0 || j < 0 || j >= keys.length) return keys;
  const out = [...keys];
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/** The list with one card taken out and put back before another (null = after the last). */
export function moveBefore(keys: string[], key: string, before: string | null): string[] {
  if (!keys.includes(key) || key === before) return keys;
  const out = keys.filter((k) => k !== key);
  const at = before === null ? -1 : out.indexOf(before);
  out.splice(at < 0 ? out.length : at, 0, key);
  return out;
}

/**
 * The cards in the order of the sets given (release order), then by collector number. Sets not
 * listed come after, by code; cards the catalogue no longer knows stay last, in the order they had.
 */
export function bySetOrder(keys: string[], info: Map<string, { set: string; n: number | null; number: string }>, sets: string[]): string[] {
  const rank = (set: string) => (sets.indexOf(set) === -1 ? sets.length : sets.indexOf(set));
  const known = keys.filter((k) => info.has(k));
  const lost = keys.filter((k) => !info.has(k));
  known.sort((a, b) => {
    const x = info.get(a)!;
    const y = info.get(b)!;
    return rank(x.set) - rank(y.set) || x.set.localeCompare(y.set) || (x.n ?? 1e9) - (y.n ?? 1e9) || x.number.localeCompare(y.number) || a.localeCompare(b);
  });
  return [...known, ...lost];
}
