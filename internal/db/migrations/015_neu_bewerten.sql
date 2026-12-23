-- Vormerkung zur Neubewertung: 1, wenn der Text einer bewerteten Stelle durch einen besseren ersetzt
-- wurde (Originaltext gefunden, Dubletten zusammengefasst) und die alte Bewertung nur vorläufig gilt.
-- Die Bewertung nimmt solche Stellen auch ohne Fingerabdruck neu auf und setzt die Spalte danach auf 0.
ALTER TABLE job ADD COLUMN neu_bewerten INTEGER NOT NULL DEFAULT 0;
