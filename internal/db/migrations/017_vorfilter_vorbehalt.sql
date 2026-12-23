-- ohne-fremdschluessel
-- Neues Vorfilter-Ergebnis «vorbehalt». SQLite kann die CHECK-Regel von job.vorfilter nicht ändern,
-- darum wird die Tabelle neu angelegt und übernommen (Vorgehen wie in 006). Die Fremdschlüssel sind
-- ausgeschaltet, damit fundort, status_verlauf und dossier nicht mitgelöscht werden; db.go prüft danach
-- foreign_key_check. Die Spalten stehen in der Reihenfolge, die sie nach den Migrationen 001 bis 015 haben.
-- Indizes und Verweise anderer Tabellen (REFERENCES job) hängen am Namen «job» und bleiben gültig.
CREATE TABLE job_neu (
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
    vorfilter        TEXT NOT NULL DEFAULT '' CHECK (vorfilter IN ('', 'ok', 'vorbehalt', 'aus')),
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
    gespraech_ort    TEXT NOT NULL DEFAULT '',
    match_bei_bewerbung INTEGER
        CHECK (match_bei_bewerbung IS NULL OR (match_bei_bewerbung >= 0 AND match_bei_bewerbung <= 100)),
    quelle_art_bei_bewerbung  TEXT,
    quelle_name_bei_bewerbung TEXT,
    firma_key        TEXT NOT NULL DEFAULT '',
    bewertet_von     TEXT NOT NULL DEFAULT '',
    bewertet_am      TEXT,
    text_versuch     TEXT,
    text_rang        INTEGER NOT NULL DEFAULT 1,
    bewertung_hash   TEXT,
    bewertung_teile  TEXT,
    neu_bewerten     INTEGER NOT NULL DEFAULT 0
);
INSERT INTO job_neu (id, dedupe_key, titel, firma, ist_vermittler, ort, pensum_min, pensum_max, text, kontakt,
        bewerbungsweg, erstmals_gesehen, zuletzt_gesehen, abgelaufen, vorfilter, vorfilter_grund, match, passt,
        fehlt, status, notizen, beworben_am, antwort_am, gespraech_am, gespraech_ort, match_bei_bewerbung,
        quelle_art_bei_bewerbung, quelle_name_bei_bewerbung, firma_key, bewertet_von, bewertet_am, text_versuch,
        text_rang, bewertung_hash, bewertung_teile, neu_bewerten)
    SELECT id, dedupe_key, titel, firma, ist_vermittler, ort, pensum_min, pensum_max, text, kontakt,
        bewerbungsweg, erstmals_gesehen, zuletzt_gesehen, abgelaufen, vorfilter, vorfilter_grund, match, passt,
        fehlt, status, notizen, beworben_am, antwort_am, gespraech_am, gespraech_ort, match_bei_bewerbung,
        quelle_art_bei_bewerbung, quelle_name_bei_bewerbung, firma_key, bewertet_von, bewertet_am, text_versuch,
        text_rang, bewertung_hash, bewertung_teile, neu_bewerten FROM job;
DROP TABLE job;
ALTER TABLE job_neu RENAME TO job;
CREATE INDEX job_status ON job (status);
CREATE INDEX job_zuletzt ON job (zuletzt_gesehen);
CREATE INDEX job_firma_key ON job (firma_key);
