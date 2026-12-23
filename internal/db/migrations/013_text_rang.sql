-- Woher der Inserat-Text einer Stelle stammt. Rangfolge: 3 Originaltext von der Firmenseite,
-- 2 Text aus Portal, Job-Mail oder Adzuna, 1 Zusammenfassung oder von aussen eingetragener Text.
-- Ein Text mit höherem Rang ersetzt einen mit tieferem, nie umgekehrt (siehe model.TextErsetzt).
ALTER TABLE job ADD COLUMN text_rang INTEGER NOT NULL DEFAULT 1;

-- Bestehende Stellen: Rang aus den Fundorten ableiten. Gehören alle Fundorte zu Quellen der Art
-- «firma», gilt 3; alle zu «portal», «mail» oder «adzuna», gilt 2. Gemischt, ohne Fundort oder mit
-- gelöschter Quelle (quelle_id NULL) ist nicht eindeutig und bekommt den tiefsten Rang 1.
-- Ohne Text bleibt der Rang 1. Diese Datei läuft vor der Zusammenführung der Dubletten (db.go).
UPDATE job SET text_rang = CASE
    WHEN text = '' THEN 1
    WHEN NOT EXISTS (SELECT 1 FROM fundort f WHERE f.job_id = job.id) THEN 1
    WHEN NOT EXISTS (SELECT 1 FROM fundort f LEFT JOIN quelle q ON q.id = f.quelle_id
                     WHERE f.job_id = job.id AND COALESCE(q.art, '') != 'firma') THEN 3
    WHEN NOT EXISTS (SELECT 1 FROM fundort f LEFT JOIN quelle q ON q.id = f.quelle_id
                     WHERE f.job_id = job.id AND COALESCE(q.art, '') NOT IN ('portal', 'mail', 'adzuna')) THEN 2
    ELSE 1
END;
