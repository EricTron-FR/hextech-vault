-- The pockets of a page: three by three unless the owner says otherwise.
ALTER TABLE binder ADD COLUMN cols INTEGER NOT NULL DEFAULT 3;
ALTER TABLE binder ADD COLUMN rows INTEGER NOT NULL DEFAULT 3;
