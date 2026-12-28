-- Ablage (STELLWERK_ABLAGE): Kopien der Dossiers und gewählte Beilagen.
-- ablage_pfad: Ordner der letzten Kopie, relativ zur Ablage; leer = noch keine Kopie.
-- ablage_offen: Marke einer noch ausstehenden Kopie; leer = nichts offen. Jede Erzeugung setzt eine neue Marke.
ALTER TABLE dossier ADD COLUMN ablage_pfad TEXT NOT NULL DEFAULT '';
ALTER TABLE dossier ADD COLUMN ablage_offen TEXT NOT NULL DEFAULT '';
CREATE INDEX dossier_ablage_offen ON dossier (id) WHERE ablage_offen <> '';
-- Gewählte Beilagen als JSON-Liste von Dateinamen; NULL = nichts gewählt, es gilt der Standard aus den Einstellungen.
ALTER TABLE job ADD COLUMN beilagen TEXT;
