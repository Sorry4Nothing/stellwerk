-- Anschreiben und Lebenslauf aus der eigenen Vorlage: ein Stand je Stelle. Die fertigen Fassungen liegen als Dossier-Versionen.
CREATE TABLE anschreiben (
    job_id          INTEGER PRIMARY KEY REFERENCES job (id),
    zustand         TEXT NOT NULL CHECK (zustand IN ('laeuft', 'entwurf', 'fehler', 'freigegeben', 'verworfen')),
    grund           TEXT NOT NULL DEFAULT '',
    teile           TEXT NOT NULL,              -- JSON: model.BriefTeile
    modell          TEXT NOT NULL DEFAULT '',
    angaben_version INTEGER NOT NULL DEFAULT 0,
    dossier_version INTEGER NOT NULL DEFAULT 0, -- 0 = kein PDF zum aktuellen Text
    automatisch     INTEGER NOT NULL DEFAULT 0,
    veraltet        INTEGER NOT NULL DEFAULT 0, -- die Angaben haben sich seither geändert
    erstellt        TEXT NOT NULL,
    geaendert       TEXT NOT NULL,
    freigegeben     TEXT
);
