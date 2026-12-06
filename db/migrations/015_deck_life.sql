-- What a deck lives through beyond its list: notes, versions kept aside, plans for the reserve
-- against each opponent, and the matches played with it. And the cards banned from tournaments.
ALTER TABLE deck ADD COLUMN notes TEXT NOT NULL DEFAULT '';
ALTER TABLE deck ADD COLUMN card_notes TEXT NOT NULL DEFAULT '{}';   -- JSON: card name → note

CREATE TABLE deck_version (
  id       INTEGER PRIMARY KEY,
  deck_id  INTEGER NOT NULL REFERENCES deck(id) ON DELETE CASCADE,
  saved_at TEXT NOT NULL,                 -- ISO date and time, Paris
  label    TEXT NOT NULL DEFAULT '',
  legend   TEXT NOT NULL DEFAULT '',      -- card key
  cards    TEXT NOT NULL                  -- JSON: [{key, zone, qty}]
);
CREATE INDEX deck_version_deck ON deck_version(deck_id, saved_at);

CREATE TABLE deck_plan (
  deck_id  INTEGER NOT NULL REFERENCES deck(id) ON DELETE CASCADE,
  opponent TEXT NOT NULL,                 -- the legend faced, as the person names it
  ins      TEXT NOT NULL DEFAULT '[]',    -- JSON: [{name, qty}] coming in from the reserve
  outs     TEXT NOT NULL DEFAULT '[]',    -- JSON: [{name, qty}] leaving the main deck
  note     TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (deck_id, opponent)
) WITHOUT ROWID;

-- A match: games won and lost (1-0 for a single game). It outlives its deck, by name.
CREATE TABLE game (
  id         INTEGER PRIMARY KEY,
  deck_id    INTEGER REFERENCES deck(id) ON DELETE SET NULL,
  deck_name  TEXT NOT NULL,
  played_on  TEXT NOT NULL,               -- YYYY-MM-DD
  opponent   TEXT NOT NULL DEFAULT '',    -- the legend faced
  wins       INTEGER NOT NULL DEFAULT 0 CHECK (wins >= 0),
  losses     INTEGER NOT NULL DEFAULT 0 CHECK (losses >= 0),
  first      TEXT NOT NULL DEFAULT '' CHECK (first IN ('', 'me', 'them')),  -- who played first in game one
  event      TEXT NOT NULL DEFAULT '',
  note       TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX game_day ON game(played_on);

CREATE TABLE card_ban (
  card_name TEXT PRIMARY KEY,
  banned_on TEXT NOT NULL DEFAULT '',
  reason    TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
