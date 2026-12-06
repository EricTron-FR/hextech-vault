-- KDA-005 was listed twice, as "005" by one source and "005*" by the other. The import now takes
-- them as one card (kda-005*). What hung on the other row moves to it, then the row goes.
-- Nothing happens on a base that does not hold both.
CREATE TEMP TABLE twin AS
SELECT old.id AS old_card, new.id AS new_card FROM card old JOIN card new ON new.riftbound_id = 'kda-005*'
WHERE old.riftbound_id = 'kda-005';
CREATE TEMP TABLE twin_finish AS
SELECT o.id AS old_finish, n.id AS new_finish FROM twin t
JOIN card_finish o ON o.card_id = t.old_card JOIN card_finish n ON n.card_id = t.new_card AND n.finish = o.finish;

UPDATE movement SET card_finish_id = (SELECT new_finish FROM twin_finish WHERE old_finish = card_finish_id)
  WHERE card_finish_id IN (SELECT old_finish FROM twin_finish);
UPDATE OR IGNORE product_card SET card_finish_id = (SELECT new_finish FROM twin_finish WHERE old_finish = card_finish_id)
  WHERE card_finish_id IN (SELECT old_finish FROM twin_finish);
DELETE FROM product_card WHERE card_finish_id IN (SELECT old_finish FROM twin_finish);
UPDATE OR IGNORE binder_card SET card_id = (SELECT new_card FROM twin) WHERE card_id IN (SELECT old_card FROM twin);
DELETE FROM binder_card WHERE card_id IN (SELECT old_card FROM twin);
UPDATE OR IGNORE wish SET card_id = (SELECT new_card FROM twin) WHERE card_id IN (SELECT old_card FROM twin);
DELETE FROM wish WHERE card_id IN (SELECT old_card FROM twin);
UPDATE OR IGNORE deck_card SET card_id = (SELECT new_card FROM twin) WHERE card_id IN (SELECT old_card FROM twin);
DELETE FROM deck_card WHERE card_id IN (SELECT old_card FROM twin);
UPDATE deck SET legend = (SELECT new_card FROM twin) WHERE legend IN (SELECT old_card FROM twin);
DELETE FROM price_watch WHERE card_id IN (SELECT old_card FROM twin);
UPDATE cardmarket_product SET card_id = NULL, match_kind = NULL WHERE card_id IN (SELECT old_card FROM twin);

DELETE FROM price_point WHERE item_kind = 'card' AND item_id IN (SELECT old_finish FROM twin_finish);
-- A finish the surviving card does not have keeps the old row alive: nothing is lost.
DELETE FROM card_finish WHERE id IN (SELECT old_finish FROM twin_finish);
DELETE FROM card WHERE id IN (SELECT old_card FROM twin) AND NOT EXISTS (SELECT 1 FROM card_finish cf WHERE cf.card_id = card.id);
DROP TABLE twin_finish;
DROP TABLE twin;
