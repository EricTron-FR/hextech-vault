-- Origine de la fiche, finition de référence du set de base, numéro Cardmarket annoncé par la source.
ALTER TABLE card ADD COLUMN source      TEXT NOT NULL DEFAULT 'openrift';  -- openrift, rifthunt, manual
ALTER TABLE card ADD COLUMN variant     TEXT;     -- Standard, Alt Art, Overnumbered, Overnumbered Signed, Promo...
ALTER TABLE card ADD COLUMN base_finish TEXT CHECK (base_finish IN ('normal','foil'));
ALTER TABLE card ADD COLUMN cm_hint     INTEGER;  -- idProduct Cardmarket donné par la source du catalogue

-- Un produit Cardmarket tel que listé, et ce à quoi il est rattaché.
CREATE TABLE IF NOT EXISTS cardmarket_product (
  id_product   INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  id_category  INTEGER NOT NULL,
  id_expansion INTEGER NOT NULL,
  date_added   TEXT,
  card_id      INTEGER REFERENCES card(id),
  product_id   INTEGER REFERENCES product(id),
  match_kind   TEXT CHECK (match_kind IN ('auto','manual','ignored')),
  first_seen   TEXT NOT NULL,
  last_seen    TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS cardmarket_product_by_card ON cardmarket_product(card_id) WHERE card_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS product_by_cardmarket ON product(cardmarket_id) WHERE cardmarket_id IS NOT NULL;

-- Le prix du full set et le coût restant se lisent sur la finition de référence, plus sur la moins chère.
DROP VIEW IF EXISTS set_overview;
DROP VIEW IF EXISTS card_status;

CREATE VIEW card_status AS
SELECT c.id AS card_id, c.set_id, c.is_base, c.base_finish,
       COALESCE((SELECT SUM(h.qty) FROM holding h
                 JOIN card_finish cf ON cf.id = h.card_finish_id
                 WHERE cf.card_id = c.id), 0)                                   AS owned_qty,
       (SELECT q.price_cents FROM card_quote q
         WHERE q.card_id = c.id AND q.finish = c.base_finish)                   AS base_cents,
       (SELECT q.low_cents FROM card_quote q
         WHERE q.card_id = c.id AND q.finish = c.base_finish)                   AS base_low_cents
FROM card c;

CREATE VIEW set_overview AS
SELECT s.id AS set_id, s.code, s.name, s.base_size,
       COALESCE(SUM(st.is_base = 1 AND st.owned_qty > 0), 0)                    AS base_owned,
       COALESCE(SUM(st.is_base = 0 AND st.owned_qty > 0), 0)                    AS extra_owned,
       COALESCE(SUM(st.is_base = 0), 0)                                         AS extra_total,
       COALESCE(SUM(CASE WHEN st.is_base = 1 THEN st.base_cents END), 0)        AS fullset_cents,
       COALESCE(SUM(CASE WHEN st.is_base = 1 AND st.owned_qty = 0
                         THEN st.base_low_cents END), 0)                        AS remaining_cents,
       COALESCE((SELECT SUM(h.qty * q.price_cents)
                 FROM holding h
                 JOIN card_quote q ON q.card_finish_id = h.card_finish_id
                 JOIN card c ON c.id = q.card_id
                 WHERE c.set_id = s.id), 0)                                     AS owned_cents
FROM card_set s
LEFT JOIN card_status st ON st.set_id = s.id
GROUP BY s.id;
