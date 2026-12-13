package session

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

// RecoveryContext is evidence, not executable instructions. It is scoped to
// the same profile/model and excludes live approvals and previews.
type RecoveryContext struct {
	Goal         string         `json:"goal"`
	TotalTurns   int            `json:"incomplete_turns"`
	Turns        []RecoveryTurn `json:"recent_turns"`
	OmittedTurns int            `json:"omitted_turns"`
}

type RecoveryTurn struct {
	Prompt     string         `json:"prompt"`
	Status     string         `json:"status"`
	Checkpoint string         `json:"last_checkpoint"`
	Partial    string         `json:"partial_response,omitempty"`
	Operations []RecoveryCall `json:"operations"`
}

type RecoveryCall struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Arguments string `json:"arguments_excerpt"`
	State     string `json:"state"`
	Result    string `json:"result_excerpt,omitempty"`
}

func excerpt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "?") + " [truncado]"
}

// PendingCount exposes only a count before identity selection.
func (s *Store) PendingCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE state IN ('review','recovering')").Scan(&n)
	return n, err
}

func (s *Store) Archive(ctx context.Context, item Session, archive bool) error {
	from, to := "review", "archived"
	if !archive {
		from, to = "archived", "review"
	}
	query := "UPDATE sessions SET state=?,updated=? WHERE id=? AND scope=? AND state=?"
	if archive {
		query = "UPDATE sessions SET state=?,updated=? WHERE id=? AND scope=? AND (state=? OR state='recovering')"
	}
	res, err := s.db.ExecContext(ctx, query, to, now(), item.ID, item.Scope, from)
	if err != nil {
		return err
	}
	return changed(res)
}

// Recovery reads incomplete turns since the last completed turn, preserving
// the first goal and three recent turns. Omitted evidence is explicit.
func (s *Store) Recovery(ctx context.Context, item Session) (RecoveryContext, error) {
	var result RecoveryContext
	var state string
	if err := s.db.QueryRowContext(ctx, "SELECT state FROM sessions WHERE id=? AND scope=?", item.ID, item.Scope).Scan(&state); err != nil {
		return result, err
	}
	if state != "review" && state != "recovering" && state != "archived" {
		return result, errors.New("sesión sin recuperación pendiente")
	}
	const incomplete = " FROM turns WHERE session_id=? AND status!='completed' AND started>coalesce((SELECT max(started) FROM turns WHERE session_id=? AND status='completed'),'')"
	if err := s.db.QueryRowContext(ctx, "SELECT count(*)"+incomplete, item.ID, item.ID).Scan(&result.TotalTurns); err != nil {
		return result, err
	}
	if result.TotalTurns == 0 {
		return result, errors.New("no hay evidencia de un turno interrumpido")
	}
	if err := s.db.QueryRowContext(ctx, "SELECT prompt"+incomplete+" ORDER BY started,id LIMIT 1", item.ID, item.ID).Scan(&result.Goal); err != nil {
		return result, err
	}
	result.Goal = excerpt(result.Goal, 4096)
	type pending struct{ id, prompt, status string }
	rows, err := s.db.QueryContext(ctx, "SELECT id,prompt,status"+incomplete+" ORDER BY started DESC,id DESC LIMIT 3", item.ID, item.ID)
	if err != nil {
		return result, err
	}
	var items []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.prompt, &p.status); err != nil {
			rows.Close()
			return result, err
		}
		items = append(items, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	result.OmittedTurns = result.TotalTurns - len(items)
	for i := len(items) - 1; i >= 0; i-- {
		p := items[i]
		turn, err := s.recoveryTurn(ctx, p.id, p.prompt, p.status)
		if err != nil {
			return result, err
		}
		result.Turns = append(result.Turns, turn)
	}
	return result, nil
}

func (s *Store) recoveryTurn(ctx context.Context, id, prompt, status string) (RecoveryTurn, error) {
	turn := RecoveryTurn{Prompt: excerpt(prompt, 1024), Status: status, Checkpoint: "turn.started"}
	rows, err := s.db.QueryContext(ctx, "SELECT kind,payload FROM events WHERE turn_id=? ORDER BY seq", id)
	if err != nil {
		return turn, err
	}
	defer rows.Close()
	index := make(map[string]int)
	for rows.Next() {
		var kind string
		var payload []byte
		if err := rows.Scan(&kind, &payload); err != nil {
			return turn, err
		}
		var e Entry
		if err := json.Unmarshal(payload, &e); err != nil {
			return turn, err
		}
		switch agent.EventKind(kind) {
		case agent.ModelDelta:
			if len(turn.Partial) < 1024 {
				turn.Partial = excerpt(turn.Partial+e.Text, 1024)
			}
		case agent.ToolRequested:
			if e.Call != nil {
				index[e.Call.ID] = len(turn.Operations)
				turn.Operations = append(turn.Operations, RecoveryCall{Name: excerpt(e.Call.Name, 128), ID: excerpt(e.Call.ID, 128), Arguments: excerpt(string(e.Call.Arguments), 512), State: "requested"})
			}
		case agent.ToolApproval, agent.ToolDecision, agent.ToolExecuting:
			if e.Call != nil {
				if i, ok := index[e.Call.ID]; ok {
					call := &turn.Operations[i]
					switch agent.EventKind(kind) {
					case agent.ToolApproval:
						call.State = "awaiting_approval"
					case agent.ToolDecision:
						if e.Decision == "denied" {
							call.State = "denied"
						} else {
							call.State = "approved_not_confirmed_started"
						}
					case agent.ToolExecuting:
						call.State = "uncertain_effect"
					}
				}
			}
		case agent.ToolCompleted:
			if e.Result != nil {
				if i, ok := index[e.Result.CallID]; ok {
					call := &turn.Operations[i]
					if call.State == "denied" {
						call.State = "denied"
					} else if e.Result.Failed && call.State == "uncertain_effect" {
						call.State = "uncertain_effect"
					} else if e.Result.Failed {
						call.State = "failed"
					} else {
						call.State = "confirmed_result"
					}
					call.Result = excerpt(e.Result.Output, 512)
				}
			}
		}
		if kind != string(agent.ModelDelta) && kind != string(agent.UsageUpdated) && kind != string(agent.TurnCancelled) && kind != string(agent.TurnFailed) {
			turn.Checkpoint = kind
		}
	}
	return turn, rows.Err()
}

// Evidence is JSON-encoded as user data, not trusted runtime instructions.
func (r RecoveryContext) Evidence() (string, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	if len(data) > 64<<10 {
		return "", errors.New("contexto de recuperación excede el límite; inspeccioná manualmente")
	}
	return string(data), nil
}
