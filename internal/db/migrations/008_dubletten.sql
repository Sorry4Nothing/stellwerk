-- Doppelte Stellen: Hilfsschlüssel für die unscharfe Suche. firma_key ist die Firma ohne
-- Rechtsform und Ortszusatz, url_key die Fund-Adresse ohne Tracking-Parameter. Beide
-- berechnet Go (internal/model/dedupe.go), darum füllt db.go sie beim Öffnen nach und
-- fasst dabei die schon vorhandenen Dubletten zusammen (einmalig, siehe dubletten.go).
ALTER TABLE job ADD COLUMN firma_key TEXT NOT NULL DEFAULT '';
CREATE INDEX job_firma_key ON job (firma_key);

ALTER TABLE fundort ADD COLUMN url_key TEXT NOT NULL DEFAULT '';
CREATE INDEX fundort_url_key ON fundort (url_key);
