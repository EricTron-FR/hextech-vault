-- Advice to buy cards to sell them later, and to sell them before their set leaves Standard.
ALTER TABLE card_set ADD COLUMN rotates_on TEXT;   -- day the set leaves Standard; NULL = never set, '' = erased: never advised
UPDATE card_set SET rotates_on = '2028-01-01' WHERE code IN ('OGN','SFD','UNL','VEN','RAD') AND rotates_on IS NULL;
UPDATE card_set SET rotates_on = '2029-01-01' WHERE code IN ('LGC','REC') AND rotates_on IS NULL;

-- A card Eric saw rise in tournaments: a signal of its own, for 60 days.
CREATE TABLE meta_flag (
  card_id    INTEGER PRIMARY KEY REFERENCES card(id) ON DELETE CASCADE,
  flagged_on TEXT NOT NULL,
  note       TEXT
);

-- A card bought to be sold again: the cards followed by « À vendre ».
ALTER TABLE purchase ADD COLUMN for_resale INTEGER NOT NULL DEFAULT 0;

-- Every piece of advice given, open while its conditions hold: the base of the record of advice.
CREATE TABLE advice (
  id              INTEGER PRIMARY KEY,
  card_finish_id  INTEGER NOT NULL REFERENCES card_finish(id),
  kind            TEXT NOT NULL CHECK (kind IN ('buy','sell')),
  started_on      TEXT NOT NULL,
  ended_on        TEXT,
  price_cents     INTEGER NOT NULL,   -- trend when opened
  low_cents       INTEGER,            -- cheapest offer when opened
  breakeven_cents INTEGER,            -- trend at which a resale covers the price and the fees
  reasons         TEXT NOT NULL,      -- JSON [{signal, text}], kept up to date while open
  missed_on       TEXT                -- first day its signals went; closed after a few such days
);
CREATE UNIQUE INDEX advice_open ON advice (card_finish_id, kind) WHERE ended_on IS NULL;
