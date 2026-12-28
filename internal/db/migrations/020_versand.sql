-- Der Versand einer Bewerbung: höchstens eine Zeile je Stelle, darum kann sie nie zweimal rausgehen.
-- Ohne ON DELETE CASCADE: eine Stelle mit Versand lässt sich nicht löschen, ohne ihn vorher umzuhängen.
CREATE TABLE versand (
    id              INTEGER PRIMARY KEY,
    job_id          INTEGER NOT NULL UNIQUE REFERENCES job (id),
    zustand         TEXT NOT NULL CHECK (zustand IN ('entwurf', 'frage_offen', 'von_hand', 'bereit', 'geplant', 'laeuft', 'verschickt', 'fehlgeschlagen', 'unklar', 'verpasst')),
    grund           TEXT NOT NULL DEFAULT '',
    empfaenger      TEXT NOT NULL,
    betreff         TEXT NOT NULL,
    text            TEXT NOT NULL,
    dossier_version INTEGER NOT NULL,
    beilagen        TEXT NOT NULL DEFAULT '[]', -- Namen als JSON, in der Reihenfolge der PDF
    datei_name      TEXT NOT NULL,              -- so heisst der Anhang
    datei_pfad      TEXT NOT NULL,              -- eingefrorene PDF, relativ zu STELLWERK_DATEN
    datei_groesse   INTEGER NOT NULL,
    datei_hash      TEXT NOT NULL,
    quelle_hash     TEXT NOT NULL,              -- Dossier-PDF und Beilagen, aus denen die Datei entstand
    pruefsumme      TEXT NOT NULL,              -- über Empfänger, Betreff, Text und Datei: das ist freigegeben
    modus           TEXT NOT NULL DEFAULT '',   -- 'test' oder 'ein', wie bei der Freigabe
    zeitpunkt       TEXT,
    message_id      TEXT NOT NULL DEFAULT '',   -- vor dem Senden gespeichert
    begonnen        TEXT,
    verschickt_am   TEXT,
    test_am         TEXT,
    geaendert       TEXT NOT NULL
);
CREATE INDEX versand_faellig ON versand (zustand, zeitpunkt);
