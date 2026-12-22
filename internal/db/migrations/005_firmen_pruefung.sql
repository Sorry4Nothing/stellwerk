-- Firmen, die Stellwerk im Umkreis entdeckt hat, und was die Prüfung der
-- Webseite ergab. «offen» wartet auf die Prüfung. «gefunden»: Karriereseite mit
-- Stellen, die Firma ist als Quelle angelegt (wird nie erneut geprüft). Alles
-- andere («keine», «verboten», «gesperrt») wird nach 30 Tagen neu geprüft.
CREATE TABLE firma_pruefung (
    host          TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    ort           TEXT NOT NULL DEFAULT '',
    website       TEXT NOT NULL,
    ergebnis      TEXT NOT NULL DEFAULT 'offen'
                  CHECK (ergebnis IN ('offen', 'gefunden', 'keine', 'verboten', 'gesperrt')),
    karriereseite TEXT NOT NULL DEFAULT '',
    geprueft      TEXT
);
