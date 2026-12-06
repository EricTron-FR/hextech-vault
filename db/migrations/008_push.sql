-- Notifications on the phone (Web Push): the keys of this server, and the devices that asked to be told.
CREATE TABLE setting (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE push_subscription (
  endpoint   TEXT PRIMARY KEY,  -- address at the browser's push service
  p256dh     TEXT NOT NULL,
  auth       TEXT NOT NULL,
  created_on TEXT NOT NULL
);
