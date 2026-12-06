-- Riftbound collection manager — SQLite schema (lot 0)
-- Conventions: money in integer cents with its original currency; dates as ISO text (YYYY-MM-DD).
-- External data (catalogue, prices, news) can be rebuilt; user data (movement, product_holding,
-- wish, deck*) cannot and is what the daily backup protects.

PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

-- ---------------------------------------------------------------- catalogue

CREATE TABLE IF NOT EXISTS card_set (
  id          INTEGER PRIMARY KEY,
  code        TEXT NOT NULL UNIQUE,            -- OGN, SFD, UNL, VEN...
  name        TEXT NOT NULL,
  released_on TEXT,
  base_size   INTEGER,                         -- N of "001..N"; NULL for annex sets (promos, boxes)
  hidden      INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS card (
  id               INTEGER PRIMARY KEY,
  riftbound_id     TEXT NOT NULL UNIQUE,       -- e.g. ogn-011-298
  set_id           INTEGER NOT NULL REFERENCES card_set(id),
  collector_number TEXT NOT NULL,              -- as printed: 011, 007a, 234...
  number_int       INTEGER,                    -- numeric part, for ordering and the 1..N test
  name             TEXT NOT NULL,
  type             TEXT,
  supertype        TEXT,
  rarity           TEXT,
  domains          TEXT,                       -- JSON array
  energy           INTEGER,
  might            INTEGER,
  power            INTEGER,
  alternate_art    INTEGER NOT NULL DEFAULT 0,
  overnumbered     INTEGER NOT NULL DEFAULT 0,
  signature        INTEGER NOT NULL DEFAULT 0,
  is_base          INTEGER NOT NULL DEFAULT 0, -- 1 = counts toward the base full set (set by the importer)
  off_catalogue    INTEGER NOT NULL DEFAULT 0, -- created by hand (regional box cards, etc.)
  image_path       TEXT,
  updated_on       TEXT
);
CREATE INDEX IF NOT EXISTS card_by_set ON card(set_id, number_int, collector_number);

CREATE TABLE IF NOT EXISTS card_finish (
  id            INTEGER PRIMARY KEY,
  card_id       INTEGER NOT NULL REFERENCES card(id) ON DELETE CASCADE,
  finish        TEXT NOT NULL CHECK (finish IN ('normal','foil')),
  cardmarket_id INTEGER,
  tcgplayer_id  INTEGER,
  manual_cents  INTEGER,                       -- hand-entered quote, used when no source prices it
  UNIQUE (card_id, finish)
);

CREATE TABLE IF NOT EXISTS product (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL,
  lang          TEXT NOT NULL DEFAULT 'EN' CHECK (lang IN ('EN','FR','ZH')),
  set_id        INTEGER REFERENCES card_set(id),
  cardmarket_id INTEGER,
  tcgplayer_id  INTEGER,
  manual_cents  INTEGER
);

CREATE TABLE IF NOT EXISTS product_card (
  product_id     INTEGER NOT NULL REFERENCES product(id) ON DELETE CASCADE,
  card_finish_id INTEGER NOT NULL REFERENCES card_finish(id),
  qty            INTEGER NOT NULL DEFAULT 1 CHECK (qty > 0),
  PRIMARY KEY (product_id, card_finish_id)
) WITHOUT ROWID;

-- ---------------------------------------------------------------- user data

-- Every stock change is one dated line; stock is never edited directly.
CREATE TABLE IF NOT EXISTS movement (
  id             INTEGER PRIMARY KEY,
  card_finish_id INTEGER NOT NULL REFERENCES card_finish(id),
  lang           TEXT NOT NULL DEFAULT 'EN' CHECK (lang IN ('EN','FR','ZH')),
  moved_on       TEXT NOT NULL,
  qty            INTEGER NOT NULL CHECK (qty <> 0),
  origin         TEXT,                         -- booster, achat, echange, full-set, coffret, scan...
  note           TEXT,
  created_at     TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS movement_by_item ON movement(card_finish_id, moved_on);
CREATE INDEX IF NOT EXISTS movement_by_day  ON movement(moved_on);

CREATE TABLE IF NOT EXISTS product_holding (
  id          INTEGER PRIMARY KEY,
  product_id  INTEGER NOT NULL REFERENCES product(id),
  state       TEXT NOT NULL DEFAULT 'sealed' CHECK (state IN ('sealed','opened')),
  acquired_on TEXT NOT NULL,
  opened_on   TEXT
);

CREATE TABLE IF NOT EXISTS wish (
  card_id INTEGER PRIMARY KEY REFERENCES card(id),
  qty     INTEGER NOT NULL DEFAULT 1,
  reason  TEXT
);

CREATE TABLE IF NOT EXISTS deck (
  id     INTEGER PRIMARY KEY,
  name   TEXT NOT NULL,
  legend INTEGER REFERENCES card(id)
);

CREATE TABLE IF NOT EXISTS deck_card (
  deck_id INTEGER NOT NULL REFERENCES deck(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL REFERENCES card(id),
  zone    TEXT NOT NULL DEFAULT 'main' CHECK (zone IN ('main','runes','side','battlefield')),
  qty     INTEGER NOT NULL CHECK (qty > 0),
  PRIMARY KEY (deck_id, card_id, zone)
) WITHOUT ROWID;

-- ---------------------------------------------------------------- daily collector

-- One row per item, source and day. Re-running the collector the same day overwrites (upsert).
CREATE TABLE IF NOT EXISTS price_point (
  item_kind   TEXT NOT NULL CHECK (item_kind IN ('card','product')), -- card => card_finish.id
  item_id     INTEGER NOT NULL,
  source      TEXT NOT NULL,                   -- cardmarket, tcgplayer
  day         TEXT NOT NULL,
  price_cents INTEGER NOT NULL,                -- trend / market price
  low_cents   INTEGER,                         -- cheapest offer, used for "cost to finish"
  currency    TEXT NOT NULL DEFAULT 'EUR',
  carried     INTEGER NOT NULL DEFAULT 0,      -- no fresh quote: last known price carried forward
  suspect     INTEGER NOT NULL DEFAULT 0,      -- one-day jump above threshold, awaiting confirmation
  PRIMARY KEY (item_kind, item_id, source, day)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS price_by_day ON price_point(day);

CREATE TABLE IF NOT EXISTS fx_rate (
  day  TEXT NOT NULL,
  pair TEXT NOT NULL,                          -- USDEUR
  rate REAL NOT NULL,
  PRIMARY KEY (day, pair)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS portfolio_snapshot (
  day                 TEXT NOT NULL,
  scope               TEXT NOT NULL,           -- 'all' or a set code
  owned_cents         INTEGER NOT NULL,
  remaining_cents     INTEGER,                 -- cost to finish the base set
  fullset_cents       INTEGER,                 -- price of one complete base set (the set index)
  market_effect_cents INTEGER NOT NULL DEFAULT 0,
  flow_effect_cents   INTEGER NOT NULL DEFAULT 0,
  card_count          INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, scope)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS news_item (
  id           INTEGER PRIMARY KEY,
  source       TEXT NOT NULL,
  title        TEXT NOT NULL,
  url          TEXT NOT NULL UNIQUE,
  published_at TEXT
);

-- ---------------------------------------------------------------- views

-- Current stock, derived from the journal.
CREATE VIEW IF NOT EXISTS holding AS
SELECT card_finish_id, lang, SUM(qty) AS qty
FROM movement
GROUP BY card_finish_id, lang
HAVING SUM(qty) > 0;

-- Latest EUR quote per card finish: Cardmarket first, then a hand-entered quote.
CREATE VIEW IF NOT EXISTS card_quote AS
SELECT cf.id AS card_finish_id, cf.card_id, cf.finish,
       COALESCE(p.price_cents, cf.manual_cents)                 AS price_cents,
       COALESCE(p.low_cents, p.price_cents, cf.manual_cents)    AS low_cents,
       p.day
FROM card_finish cf
LEFT JOIN price_point p
  ON p.item_kind = 'card' AND p.item_id = cf.id AND p.source = 'cardmarket'
 AND p.day = (SELECT MAX(day) FROM price_point
              WHERE item_kind = 'card' AND item_id = cf.id AND source = 'cardmarket');

-- Per card: copies owned (all finishes and languages) and its cheapest version.
CREATE VIEW IF NOT EXISTS card_status AS
SELECT c.id AS card_id, c.set_id, c.is_base,
       COALESCE((SELECT SUM(h.qty) FROM holding h
                 JOIN card_finish cf ON cf.id = h.card_finish_id
                 WHERE cf.card_id = c.id), 0)                                   AS owned_qty,
       (SELECT MIN(q.price_cents) FROM card_quote q WHERE q.card_id = c.id)     AS cheapest_cents,
       (SELECT MIN(q.low_cents)   FROM card_quote q WHERE q.card_id = c.id)     AS cheapest_low_cents
FROM card c;

-- One line per set: both counters and the three amounts.
CREATE VIEW IF NOT EXISTS set_overview AS
SELECT s.id AS set_id, s.code, s.name, s.base_size,
       COALESCE(SUM(st.is_base = 1 AND st.owned_qty > 0), 0)                    AS base_owned,
       COALESCE(SUM(st.is_base = 0 AND st.owned_qty > 0), 0)                    AS extra_owned,
       COALESCE(SUM(st.is_base = 0), 0)                                         AS extra_total,
       COALESCE(SUM(CASE WHEN st.is_base = 1 THEN st.cheapest_cents END), 0)    AS fullset_cents,
       COALESCE(SUM(CASE WHEN st.is_base = 1 AND st.owned_qty = 0
                         THEN st.cheapest_low_cents END), 0)                    AS remaining_cents,
       COALESCE((SELECT SUM(h.qty * q.price_cents)
                 FROM holding h
                 JOIN card_quote q ON q.card_finish_id = h.card_finish_id
                 JOIN card c ON c.id = q.card_id
                 WHERE c.set_id = s.id), 0)                                     AS owned_cents
FROM card_set s
LEFT JOIN card_status st ON st.set_id = s.id
GROUP BY s.id;
