-- Firmen, die sich über Initiativbewerbungen freuen. Keine Stellen: ohne Match, nie in der Stellenliste.
CREATE TABLE initiativ (
    id               INTEGER PRIMARY KEY,
    firma            TEXT NOT NULL,
    ort              TEXT NOT NULL DEFAULT '',
    url              TEXT NOT NULL,
    url_key          TEXT NOT NULL UNIQUE,
    kontakt          TEXT NOT NULL DEFAULT '',
    erstmals_gesehen TEXT NOT NULL,
    zuletzt_gesehen  TEXT NOT NULL
);
