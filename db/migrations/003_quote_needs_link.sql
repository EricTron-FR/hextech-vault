-- A card finish that is no longer attached to a Cardmarket product must not keep
-- showing that product's last price: its history belonged to another product.
-- Price points are kept (never rewritten); the quote simply stops reading them.
DROP VIEW IF EXISTS card_quote;

CREATE VIEW card_quote AS
SELECT cf.id AS card_finish_id, cf.card_id, cf.finish,
       COALESCE(p.price_cents, cf.manual_cents)                 AS price_cents,
       COALESCE(p.low_cents, p.price_cents, cf.manual_cents)    AS low_cents,
       p.day
FROM card_finish cf
LEFT JOIN price_point p
  ON cf.cardmarket_id IS NOT NULL
 AND p.item_kind = 'card' AND p.item_id = cf.id AND p.source = 'cardmarket'
 AND p.day = (SELECT MAX(day) FROM price_point
              WHERE item_kind = 'card' AND item_id = cf.id AND source = 'cardmarket');
