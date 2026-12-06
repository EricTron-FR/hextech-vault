-- An alert is shown in the app until its owner has read it.
ALTER TABLE wish ADD COLUMN alert_seen INTEGER NOT NULL DEFAULT 1;  -- 0 = alerted_cents is news
