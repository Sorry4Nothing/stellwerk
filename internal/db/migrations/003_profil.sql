-- Strukturiertes Profil (Kenntnisse, Erfahrung, Angaben) und hochgeladene Lebensläufe.
-- Enthält Personendaten: nur über die API les- und schreibbar, geht mit der täglichen Sicherung mit.

-- Jede Änderung ist eine neue Zeile. Die neueste gilt, frühere bleiben als Verlauf.
CREATE TABLE profil_version (
    id      INTEGER PRIMARY KEY,
    erstellt TEXT NOT NULL,
    quelle  TEXT NOT NULL CHECK (quelle IN ('manuell', 'lebenslauf')),
    json    TEXT NOT NULL
);

-- Ein hochgeladener Lebenslauf. Die Datei liegt im Datenordner (datei ist relativ dazu
-- und vom Server vergeben, nie der Name des Nutzers). kandidat ist das daraus gelesene Profil.
-- offen = die Unterschiede zum Profil warten noch auf Übernehmen oder Verwerfen.
CREATE TABLE lebenslauf (
    id       INTEGER PRIMARY KEY,
    erstellt TEXT NOT NULL,
    typ      TEXT NOT NULL CHECK (typ IN ('docx', 'pdf', 'md', 'txt')),
    groesse  INTEGER NOT NULL,
    datei    TEXT NOT NULL,
    kandidat TEXT NOT NULL,
    offen    INTEGER NOT NULL DEFAULT 1
);
