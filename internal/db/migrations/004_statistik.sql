-- Statistik: Match und Quelle zum Zeitpunkt der Bewerbung festhalten.
-- Der Match kann später ändern, die Statistik «Bringt ein hoher Match mehr?»
-- braucht aber den Wert von damals. NULL bei quelle_art_bei_bewerbung heisst:
-- noch nicht festgehalten (die Stelle ist nicht beworben). '' heisst: von Hand
-- eingetragen, ohne Quelle. match_bei_bewerbung NULL heisst: noch nicht bewertet.
ALTER TABLE job ADD COLUMN match_bei_bewerbung INTEGER
    CHECK (match_bei_bewerbung IS NULL OR (match_bei_bewerbung >= 0 AND match_bei_bewerbung <= 100));
ALTER TABLE job ADD COLUMN quelle_art_bei_bewerbung TEXT;
ALTER TABLE job ADD COLUMN quelle_name_bei_bewerbung TEXT;

-- Bestehende Bewerbungen: bester bekannter Stand (aktueller Match, erster Fundort mit Quelle).
UPDATE job SET
    match_bei_bewerbung = match,
    quelle_art_bei_bewerbung = COALESCE((SELECT q.art FROM fundort f JOIN quelle q ON q.id = f.quelle_id
        WHERE f.job_id = job.id ORDER BY f.erstmals_gesehen, f.id LIMIT 1), ''),
    quelle_name_bei_bewerbung = COALESCE((SELECT q.name FROM fundort f JOIN quelle q ON q.id = f.quelle_id
        WHERE f.job_id = job.id ORDER BY f.erstmals_gesehen, f.id LIMIT 1), '')
WHERE beworben_am IS NOT NULL
   OR EXISTS (SELECT 1 FROM status_verlauf v WHERE v.job_id = job.id AND v.nach = 'beworben');

-- Die Statistik liest je Stelle die ersten Schritte aus dem Verlauf.
CREATE INDEX verlauf_nach ON status_verlauf (job_id, nach);
