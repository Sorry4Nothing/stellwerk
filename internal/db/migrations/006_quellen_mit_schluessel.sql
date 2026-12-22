-- ohne-fremdschluessel
-- Neue Quellenarten «adzuna» und «websuche». SQLite kann die CHECK-Regel nicht
-- ändern, darum wird die Tabelle neu angelegt und übernommen (Vorgehen aus der
-- SQLite-Dokumentation). Die Fremdschlüssel sind dabei ausgeschaltet, damit
-- lauf und fundort nicht mitgelöscht werden; db.go prüft danach foreign_key_check.
CREATE TABLE quelle_neu (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    art           TEXT NOT NULL CHECK (art IN ('portal', 'firma', 'mail', 'adzuna', 'websuche')),
    adresse       TEXT NOT NULL DEFAULT '',
    aktiv         INTEGER NOT NULL DEFAULT 1,
    zustand       TEXT NOT NULL DEFAULT 'ok' CHECK (zustand IN ('ok', 'angehalten', 'fehler')),
    zustand_grund TEXT NOT NULL DEFAULT '',
    letzter_lauf  TEXT,
    letzte_anzahl INTEGER NOT NULL DEFAULT 0
);
INSERT INTO quelle_neu (id, name, art, adresse, aktiv, zustand, zustand_grund, letzter_lauf, letzte_anzahl)
    SELECT id, name, art, adresse, aktiv, zustand, zustand_grund, letzter_lauf, letzte_anzahl FROM quelle;
DROP TABLE quelle;
ALTER TABLE quelle_neu RENAME TO quelle;
