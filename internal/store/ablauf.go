package store

import (
	"context"
	"time"
)

// AbgelaufenMarkieren setzt Stellen auf «abgelaufen», die ein vollständiger
// Lauf der Quelle nicht mehr gesehen hat. vor ist der Start dieses Laufs.
//
// Nur Stellen, deren Fundorte ALLE zu dieser Quelle gehören, werden markiert:
// eine von Hand eingetragene Stelle oder eine, die eine andere Quelle noch
// listet, bleibt offen. Der Aufrufer ruft das nur nach einem fehlerfreien Lauf
// auf, sonst würde eine Störung alle Stellen «ablaufen» lassen.
func (s *Store) AbgelaufenMarkieren(ctx context.Context, quelleID int64, vor time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE job SET abgelaufen = 1
		WHERE abgelaufen = 0
		  AND id IN (SELECT job_id FROM fundort WHERE quelle_id = ?)
		  AND id NOT IN (SELECT job_id FROM fundort WHERE quelle_id IS NULL OR quelle_id != ?)
		  AND id NOT IN (SELECT job_id FROM fundort WHERE zuletzt_gesehen >= ?)`,
		quelleID, quelleID, zeitText(vor))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
