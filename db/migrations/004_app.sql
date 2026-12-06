-- Lot 1 : un ajout en masse (full set, coffret) partage un identifiant de lot, et une annulation
-- est une ligne inverse qui désigne la ligne annulée. L'index empêche d'annuler deux fois.
ALTER TABLE movement ADD COLUMN batch    TEXT;
ALTER TABLE movement ADD COLUMN reverses INTEGER REFERENCES movement(id);
CREATE UNIQUE INDEX movement_reverses ON movement(reverses) WHERE reverses IS NOT NULL;
CREATE INDEX movement_by_batch ON movement(batch) WHERE batch IS NOT NULL;
