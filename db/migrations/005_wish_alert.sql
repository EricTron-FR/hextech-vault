-- A wish may carry a price under which its owner wants to be told.
ALTER TABLE wish ADD COLUMN max_cents     INTEGER;  -- alert when the card costs this or less; NULL = no alert
ALTER TABLE wish ADD COLUMN alerted_cents INTEGER;  -- price of the last alert sent; NULL = none pending
ALTER TABLE wish ADD COLUMN alerted_on    TEXT;
