-- Nachweis der Arbeitsbemühungen: höchstens eine Zeile je Stelle, darum zählt keine Bewerbung doppelt.
-- Ohne Zeile gilt «offen». Ohne ON DELETE CASCADE, wie bei versand: ein Nachweis verschwindet nie mit der Stelle.
CREATE TABLE nachweis (
    id             INTEGER PRIMARY KEY,
    job_id         INTEGER NOT NULL UNIQUE REFERENCES job (id),
    von_hand_am    TEXT,                     -- selbst verschickt an diesem Tag (12 Uhr Ortszeit), vom Nutzer genannt
    weg            TEXT NOT NULL DEFAULT '' CHECK (weg IN ('', 'elektronisch', 'brieflich', 'persoenlich', 'telefonisch')),
    zustand        TEXT NOT NULL DEFAULT 'offen' CHECK (zustand IN ('offen', 'uebertragen', 'fehlgeschlagen')),
    grund          TEXT NOT NULL DEFAULT '', -- warum die Übertragung nicht ging
    uebertragen_am TEXT,
    -- Angaben, die das amtliche Formular verlangt. NULL = nichts gesagt, dann gilt, was die Stelle hergibt.
    strasse        TEXT,
    plz_ort        TEXT,
    kontaktperson  TEXT,
    email          TEXT,
    link           TEXT,
    telefon        TEXT,
    zuweisung_rav  INTEGER CHECK (zuweisung_rav IN (0, 1)),
    pensum         TEXT CHECK (pensum IN ('vollzeit', 'teilzeit')),
    absagegrund    TEXT,
    geaendert      TEXT NOT NULL,
    CHECK ((von_hand_am IS NULL) = (weg = '')),
    CHECK ((uebertragen_am IS NOT NULL) = (zustand = 'uebertragen'))
);
