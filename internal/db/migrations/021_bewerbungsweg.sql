-- Wohin eine Bewerbung geht und woher Stellwerk das weiss (model.Bewerbungsweg). Das ältere Freitextfeld
-- «bewerbungsweg» bleibt, wie es ist. weg_art: '' noch unbekannt, 'mail', 'formular' oder 'keiner'
-- (gesucht und nichts gefunden: von Hand nötig).
ALTER TABLE job ADD COLUMN weg_art TEXT NOT NULL DEFAULT '' CHECK (weg_art IN ('', 'mail', 'formular', 'keiner'));
ALTER TABLE job ADD COLUMN weg_adresse TEXT NOT NULL DEFAULT '';
ALTER TABLE job ADD COLUMN weg_fundstelle TEXT NOT NULL DEFAULT '';
-- 0: allgemeine Adresse der Firma, nicht aus dem Inserat.
ALTER TABLE job ADD COLUMN weg_aus_inserat INTEGER NOT NULL DEFAULT 0;
-- 1: vom Nutzer gesetzt oder bestätigt. Die Automatik ändert den Weg dann nie mehr.
ALTER TABLE job ADD COLUMN weg_fest INTEGER NOT NULL DEFAULT 0;
