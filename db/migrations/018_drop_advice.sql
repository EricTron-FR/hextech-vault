-- The advice to buy and sell (migration 017) was taken out of the app: its tables and columns go.
-- 017 stays so that the numbering of the migrations matches on every database.
DROP TABLE IF EXISTS advice;
DROP TABLE IF EXISTS meta_flag;
ALTER TABLE card_set DROP COLUMN rotates_on;
ALTER TABLE purchase DROP COLUMN for_resale;
DELETE FROM setting WHERE key IN ('advice_fee_bp', 'advice_fee_fixed_cents');
