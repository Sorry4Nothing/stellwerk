-- Einstellungen aus dem Dashboard (Zuhause, Umkreis, Stichwörter ...) und der
-- Zwischenspeicher für Orte, damit jeder Ort höchstens einmal bei Nominatim angefragt wird.

-- Schlüssel und Wert (JSON-Text). Fehlt ein Schlüssel, gilt die Vorgabe aus config.yaml.
CREATE TABLE einstellung (
    schluessel TEXT PRIMARY KEY,
    wert       TEXT NOT NULL
);

-- Ort (kleingeschrieben, Leerzeichen vereinheitlicht) -> Koordinaten.
-- gefunden = 0 heisst: Nominatim kennt den Ort nicht, auch das wird nicht erneut gefragt.
CREATE TABLE geocache (
    anfrage  TEXT PRIMARY KEY,
    gefunden INTEGER NOT NULL,
    lat      REAL NOT NULL DEFAULT 0,
    lon      REAL NOT NULL DEFAULT 0,
    name     TEXT NOT NULL DEFAULT '',
    zeit     TEXT NOT NULL
);
