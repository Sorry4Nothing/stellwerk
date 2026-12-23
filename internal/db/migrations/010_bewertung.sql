-- Bewertung mit dem lokalen Modell: wer hat wann bewertet, dazu die letzten Läufe
-- (für «letzter Lauf, Modell, Fehler» im Dashboard). Bestehende Bewertungen
-- behalten einen leeren Modellnamen: sie sind von Hand oder von aussen gesetzt.
ALTER TABLE job ADD COLUMN bewertet_von TEXT NOT NULL DEFAULT '';
ALTER TABLE job ADD COLUMN bewertet_am TEXT;

CREATE TABLE bewertung_lauf (
    id       INTEGER PRIMARY KEY,
    start    TEXT NOT NULL,
    ende     TEXT,
    modell   TEXT NOT NULL DEFAULT '',
    geprueft INTEGER NOT NULL DEFAULT 0,
    bewertet INTEGER NOT NULL DEFAULT 0,
    fehler   TEXT NOT NULL DEFAULT ''
);
