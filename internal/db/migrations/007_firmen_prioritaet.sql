-- IT-Firmen werden zuerst geprüft: prioritaet 1 für IT-Firmen, sonst 0. Die Regel
-- steht in internal/entdecken/it.go; die Werte setzt die nächste Firmenliste
-- (bestehende Zeilen bleiben unverändert und gelten bis dahin als 0).
-- Die Fristen fürs Neu-Prüfen rechnet die Abfrage aus «geprueft», dafür braucht es keine Spalte.
ALTER TABLE firma_pruefung ADD COLUMN prioritaet INTEGER NOT NULL DEFAULT 0;
