-- A deck names its chosen champion apart from the main deck, as deck lists do.
-- The zone is checked by the table, so the table is rebuilt with the new zone allowed.
CREATE TABLE deck_card_new (
  deck_id INTEGER NOT NULL REFERENCES deck(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL REFERENCES card(id),
  zone    TEXT NOT NULL DEFAULT 'main' CHECK (zone IN ('main','champion','runes','side','battlefield')),
  qty     INTEGER NOT NULL CHECK (qty > 0),
  PRIMARY KEY (deck_id, card_id, zone)
) WITHOUT ROWID;
INSERT INTO deck_card_new (deck_id, card_id, zone, qty) SELECT deck_id, card_id, zone, qty FROM deck_card;
DROP TABLE deck_card;
ALTER TABLE deck_card_new RENAME TO deck_card;
