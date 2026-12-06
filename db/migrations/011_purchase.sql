-- What was paid for an entry of the journal or for a sealed product: the base of gains and losses.
CREATE TABLE purchase (
  id         INTEGER PRIMARY KEY,
  kind       TEXT NOT NULL CHECK (kind IN ('movement', 'holding')),
  ref_id     INTEGER NOT NULL,      -- movement.id or product_holding.id
  paid_cents INTEGER NOT NULL,      -- for the whole line (all its copies) or the whole product
  UNIQUE (kind, ref_id)
);
