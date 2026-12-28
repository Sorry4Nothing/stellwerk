-- Kürzel der Firma («ABC»), das erst ein späterer Fund oder eine zusammengeführte Stelle nannte.
-- Leer, wenn es schon im Feld firma steht oder keines bekannt ist.
ALTER TABLE job ADD COLUMN firma_kuerzel TEXT NOT NULL DEFAULT '';
