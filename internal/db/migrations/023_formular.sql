-- Bewerbungen über das Online-Formular einer Firma.
-- «formular» hält den letzten Durchgang des Browser-Diensts je Stelle: was er bekam und was er im Formular fand.
CREATE TABLE formular (
    id            INTEGER PRIMARY KEY,
    job_id        INTEGER NOT NULL UNIQUE REFERENCES job (id),
    zustand       TEXT NOT NULL CHECK (zustand IN ('laeuft', 'fragen', 'bereit', 'von_hand', 'fehler')),
    grund         TEXT NOT NULL DEFAULT '',
    auftrag       TEXT NOT NULL,              -- JSON: Adresse, Angaben, Antworten, Dateien
    felder        TEXT NOT NULL DEFAULT '[]', -- JSON, wie der Dienst sie las
    fingerabdruck TEXT NOT NULL DEFAULT '',
    bilder        INTEGER NOT NULL DEFAULT 0,
    belege        INTEGER NOT NULL DEFAULT 0, -- Bilder nach dem Absenden
    begonnen      TEXT NOT NULL,
    geprueft_am   TEXT
);
-- Antworten, die der Nutzer für spätere Formulare merken will.
CREATE TABLE formular_antwort (
    schluessel TEXT PRIMARY KEY,
    wert       TEXT NOT NULL,
    geaendert  TEXT NOT NULL
);
ALTER TABLE versand ADD COLUMN art TEXT NOT NULL DEFAULT 'mail' CHECK (art IN ('mail', 'formular'));
ALTER TABLE versand ADD COLUMN formular TEXT NOT NULL DEFAULT ''; -- JSON: genau der freigegebene Auftrag mit Fingerabdruck
