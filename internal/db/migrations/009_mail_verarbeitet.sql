-- Gelesene Job-Mails. Eine Mail gilt als verarbeitet, wenn ihre Stellen übernommen sind.
-- (uid_validity, uid) erkennt dieselbe Mail im selben Ordner, die Message-ID auch dann,
-- wenn der Server die UIDs neu vergibt (UIDVALIDITY ändert sich). Gespeichert werden nur
-- diese Kennungen, nie Absender, Betreff oder Text.
CREATE TABLE mail_verarbeitet (
    id           INTEGER PRIMARY KEY,
    quelle_id    INTEGER NOT NULL REFERENCES quelle (id) ON DELETE CASCADE,
    uid_validity INTEGER NOT NULL,
    uid          INTEGER NOT NULL,
    message_id   TEXT NOT NULL DEFAULT '',
    verarbeitet  TEXT NOT NULL,
    UNIQUE (quelle_id, uid_validity, uid)
);
CREATE INDEX mail_verarbeitet_message_id ON mail_verarbeitet (quelle_id, message_id) WHERE message_id <> '';
