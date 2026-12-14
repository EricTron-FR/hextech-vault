-- What a removal of the journal brought in when it was a sale, for the whole line: the gain made.
CREATE TABLE sale (
  movement_id    INTEGER PRIMARY KEY REFERENCES movement(id),
  received_cents INTEGER NOT NULL
);
