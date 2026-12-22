-- Erstes Schema. Zeiten stehen als Text im Format RFC 3339 (UTC).

CREATE TABLE quelle (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    art           TEXT NOT NULL CHECK (art IN ('portal', 'firma', 'mail')),
    adresse       TEXT NOT NULL DEFAULT '',
    aktiv         INTEGER NOT NULL DEFAULT 1,
    zustand       TEXT NOT NULL DEFAULT 'ok' CHECK (zustand IN ('ok', 'angehalten', 'fehler')),
    zustand_grund TEXT NOT NULL DEFAULT '',
    letzter_lauf  TEXT,
    letzte_anzahl INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE job (
    id               INTEGER PRIMARY KEY,
    dedupe_key       TEXT NOT NULL UNIQUE,
    titel            TEXT NOT NULL,
    firma            TEXT NOT NULL DEFAULT '',
    ist_vermittler   INTEGER NOT NULL DEFAULT 0,
    ort              TEXT NOT NULL DEFAULT '',
    pensum_min       INTEGER NOT NULL DEFAULT 0,
    pensum_max       INTEGER NOT NULL DEFAULT 0,
    text             TEXT NOT NULL DEFAULT '',
    kontakt          TEXT NOT NULL DEFAULT '',
    bewerbungsweg    TEXT NOT NULL DEFAULT '',
    erstmals_gesehen TEXT NOT NULL,
    zuletzt_gesehen  TEXT NOT NULL,
    abgelaufen       INTEGER NOT NULL DEFAULT 0,
    vorfilter        TEXT NOT NULL DEFAULT '' CHECK (vorfilter IN ('', 'ok', 'aus')),
    vorfilter_grund  TEXT NOT NULL DEFAULT '',
    match            INTEGER CHECK (match IS NULL OR (match >= 0 AND match <= 100)),
    passt            TEXT NOT NULL DEFAULT '',
    fehlt            TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'gefunden' CHECK (status IN
        ('gefunden', 'dossier_bereit', 'beworben', 'antwort', 'gespraech', 'zusage', 'absage', 'passt_nicht')),
    notizen          TEXT NOT NULL DEFAULT '',
    beworben_am      TEXT,
    antwort_am       TEXT,
    gespraech_am     TEXT,
    gespraech_ort    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX job_status ON job (status);
CREATE INDEX job_zuletzt ON job (zuletzt_gesehen);

CREATE TABLE fundort (
    id               INTEGER PRIMARY KEY,
    job_id           INTEGER NOT NULL REFERENCES job (id) ON DELETE CASCADE,
    quelle_id        INTEGER REFERENCES quelle (id) ON DELETE SET NULL,
    url              TEXT NOT NULL,
    erstmals_gesehen TEXT NOT NULL,
    zuletzt_gesehen  TEXT NOT NULL,
    UNIQUE (job_id, url)
);

CREATE TABLE lauf (
    id        INTEGER PRIMARY KEY,
    quelle_id INTEGER NOT NULL REFERENCES quelle (id) ON DELETE CASCADE,
    start     TEXT NOT NULL,
    ende      TEXT,
    gefunden  INTEGER NOT NULL DEFAULT 0,
    neu       INTEGER NOT NULL DEFAULT 0,
    fehler    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX lauf_quelle ON lauf (quelle_id, start);

CREATE TABLE status_verlauf (
    id     INTEGER PRIMARY KEY,
    job_id INTEGER NOT NULL REFERENCES job (id) ON DELETE CASCADE,
    von    TEXT NOT NULL,
    nach   TEXT NOT NULL,
    zeit   TEXT NOT NULL,
    notiz  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX verlauf_job ON status_verlauf (job_id, zeit);

CREATE TABLE dossier (
    id        INTEGER PRIMARY KEY,
    job_id    INTEGER NOT NULL REFERENCES job (id) ON DELETE CASCADE,
    version   INTEGER NOT NULL,
    json      TEXT NOT NULL,
    docx_pfad TEXT NOT NULL DEFAULT '',
    pdf_pfad  TEXT NOT NULL DEFAULT '',
    erstellt  TEXT NOT NULL,
    UNIQUE (job_id, version)
);
