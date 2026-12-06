-- An owned card may carry a price from which its owner wants to be told: the time to sell.
CREATE TABLE price_watch (
  card_id       INTEGER PRIMARY KEY REFERENCES card(id) ON DELETE CASCADE,
  min_cents     INTEGER NOT NULL,            -- alert when an owned finish is quoted this or more
  alerted_cents INTEGER,                     -- quote of the last alert; NULL = none pending
  alerted_on    TEXT,
  alert_seen    INTEGER NOT NULL DEFAULT 1   -- 0 = alerted_cents is news
);
