package store

import (
	"context"
	"encoding/json"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

// HerkunftSetzen trägt bei jeder Stelle ein, aus welchen Quellen sie stammt: jede Quelle einmal,
// die erste Fundstelle zuerst. Fundorte ohne Quelle (Import, API) zählen nicht.
func (s *Store) HerkunftSetzen(ctx context.Context, jobs []model.Job) error {
	stelle := make(map[int64]*model.Job, len(jobs))
	ids := make([]int64, len(jobs))
	for i := range jobs {
		ids[i] = jobs[i].ID
		stelle[jobs[i].ID] = &jobs[i]
	}
	// Als JSON, weil die Karte Tausende Stellen auf einmal fragt.
	liste, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT f.job_id, q.name, q.art FROM fundort f JOIN quelle q ON q.id = f.quelle_id
		WHERE f.job_id IN (SELECT value FROM json_each(?)) GROUP BY f.job_id, q.id ORDER BY MIN(f.id)`, string(liste))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var h model.Herkunft
		if err := rows.Scan(&id, &h.Name, &h.Art); err != nil {
			return err
		}
		stelle[id].Quellen = append(stelle[id].Quellen, h)
	}
	return rows.Err()
}
