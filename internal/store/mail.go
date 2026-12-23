package store

import "context"

// MailBekannt sagt, ob die Mail schon verarbeitet ist: gleiche UID im gleichen Ordnerstand
// (uidValidity) oder, wenn messageID nicht leer ist, gleiche Message-ID.
func (s *Store) MailBekannt(ctx context.Context, quelleID int64, uidValidity, uid uint32, messageID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mail_verarbeitet
		WHERE quelle_id = ? AND ((uid_validity = ? AND uid = ?) OR (? <> '' AND message_id = ?))`,
		quelleID, uidValidity, uid, messageID, messageID).Scan(&n)
	return n > 0, err
}

// MailMerken hält fest, dass die Mail verarbeitet ist. Ein zweiter Aufruf ändert nichts.
func (s *Store) MailMerken(ctx context.Context, quelleID int64, uidValidity, uid uint32, messageID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO mail_verarbeitet (quelle_id, uid_validity, uid, message_id, verarbeitet)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (quelle_id, uid_validity, uid) DO NOTHING`,
		quelleID, uidValidity, uid, messageID, zeitText(s.jetzt()))
	return err
}
