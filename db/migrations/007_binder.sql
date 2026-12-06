-- A binder is a named, ordered choice of cards, leafed through page by page. It holds no stock:
-- what is owned stays in the movements.
CREATE TABLE binder (
  id   INTEGER PRIMARY KEY,
  name TEXT NOT NULL
);
CREATE TABLE binder_card (
  binder_id INTEGER NOT NULL REFERENCES binder(id) ON DELETE CASCADE,
  card_id   INTEGER NOT NULL REFERENCES card(id),
  pos       INTEGER NOT NULL,  -- pocket, from 0
  PRIMARY KEY (binder_id, card_id)
);
