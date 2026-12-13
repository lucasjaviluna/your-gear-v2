package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

func (s *Store) AutoCompact(ctx context.Context, scope string) (bool, error) {
	var enabled bool
	err := s.db.QueryRowContext(ctx, "SELECT auto_compact FROM context_settings WHERE scope=?", scope).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return enabled, err
}

func (s *Store) SetAutoCompact(ctx context.Context, scope string, enabled bool) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO context_settings(scope,auto_compact) VALUES(?,?) ON CONFLICT(scope) DO UPDATE SET auto_compact=excluded.auto_compact", scope, enabled)
	return err
}

func (s *Store) ContextSummary(ctx context.Context, item Session) (Entry, error) {
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT e.payload FROM events e
		JOIN turns t ON t.id=e.turn_id JOIN sessions s ON s.id=t.session_id
		WHERE s.id=? AND s.scope=? AND t.status='completed' AND e.kind='context.compacted'
		ORDER BY t.rowid DESC, e.seq DESC LIMIT 1`, item.ID, item.Scope).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, nil
	}
	if err != nil {
		return Entry{}, err
	}
	var entry Entry
	err = json.Unmarshal(payload, &entry)
	return entry, err
}
