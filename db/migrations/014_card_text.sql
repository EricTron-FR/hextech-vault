-- What each card says, in English and in Chinese (traditional and simplified), to show a card to
-- an opponent who reads another language. Keyed by the card's English name: every printing of a
-- card says the same thing.
CREATE TABLE card_text (
  card_name    TEXT NOT NULL,
  lang         TEXT NOT NULL CHECK (lang IN ('EN','TC','SC')),
  printed_name TEXT NOT NULL,
  rules        TEXT NOT NULL DEFAULT '',
  effect       TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (card_name, lang)
) WITHOUT ROWID;
