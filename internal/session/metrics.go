package session

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/lucasjaviluna/your-gear-v2/internal/telemetry"
)

// Metrics reads only the dedicated projection. Never fall back to raw journal
// payloads, even for sessions that predate the migration.
func (s *Store) Metrics(ctx context.Context, scope, id string) (telemetry.Report, error) {
	const query = `WITH recent AS (
		SELECT t.id,t.started,t.status FROM turns t JOIN sessions s ON s.id=t.session_id
		WHERE s.scope=? AND s.id=? ORDER BY t.started DESC,t.id DESC LIMIT 101
	)
	SELECT r.id,r.status,e.metric FROM recent r
	LEFT JOIN events e ON e.turn_id=r.id AND e.metric IS NOT NULL
	ORDER BY r.started DESC,r.id DESC,e.seq`
	rows, err := s.db.QueryContext(ctx, query, scope, id)
	if err != nil {
		return telemetry.Report{}, err
	}
	defer rows.Close()
	r := telemetry.Report{Version: 1}
	var turn telemetry.Turn
	var prev string
	count := 0
	for rows.Next() {
		var key, status string
		var raw []byte
		if err := rows.Scan(&key, &status, &raw); err != nil {
			return telemetry.Report{}, err
		}
		if key != prev {
			if prev != "" {
				r.Add(turn)
			}
			if count == 100 {
				r.Truncated = true
				break
			}
			count++
			prev = key
			turn = telemetry.NewTurn(key, status)
		}
		if raw == nil {
			continue
		}
		var e telemetry.Event
		if len(raw) > 4096 || json.Unmarshal(raw, &e) != nil || !e.Valid() || len(turn.Events) >= 256 {
			return telemetry.Report{}, errors.New("registro de métricas inválido")
		}
		turn.Events = append(turn.Events, e)
	}
	if err := rows.Err(); err != nil {
		return telemetry.Report{}, err
	}
	if count == 0 {
		return telemetry.Report{}, errors.New("sin turnos para esta sesión")
	}
	if !r.Truncated {
		r.Add(turn)
	}
	return r, nil
}
