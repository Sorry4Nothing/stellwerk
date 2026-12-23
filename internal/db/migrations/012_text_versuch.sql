-- Wann Stellwerk zuletzt versucht hat, den fehlenden Inserat-Text bei der Karriereseite
-- der Firma zu holen. Je Stelle höchstens ein Versuch pro Woche (leer: noch nie versucht).
ALTER TABLE job ADD COLUMN text_versuch TEXT;
