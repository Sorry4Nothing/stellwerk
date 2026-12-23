-- Fingerabdruck der Bewertung: woraus der Match entstand (Suchprofil, Fähigkeiten, Prompt, Inserat).
-- bewertung_hash ist der Hash über alle vier, bewertung_teile hält die vier Einzel-Hashes als JSON,
-- damit sich zeigen lässt, was sich geändert hat. NULL heisst: ohne Fingerabdruck bewertet
-- (alle bisherigen Bewertungen, auch die von aussen gesetzten).
ALTER TABLE job ADD COLUMN bewertung_hash TEXT;
ALTER TABLE job ADD COLUMN bewertung_teile TEXT;
