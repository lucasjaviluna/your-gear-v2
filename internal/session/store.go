// Package session owns YG2's local operational history, independently of YTK.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/telemetry"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
	_ "modernc.org/sqlite"
)

const (
	maxSessions = 200
	maxHistory  = 4 << 20
	maxJournal  = 32 << 20
)

// SessionStore is the operational persistence contract used by the TUI.
// Optional memory bindings never own the operational session.
type SessionStore interface {
	Create(context.Context, string, string) (Session, error)
	List(context.Context, string) ([]Session, error)
	Load(context.Context, string, string) (Session, error)
	Begin(context.Context, Session, string) (TurnJournal, error)
	Review(context.Context, Session) error
	Delete(context.Context, Session) error
	Inspect(context.Context, Session) (string, error)
	Diagnostic(context.Context) error
	PendingCount(context.Context) (int, error)
	Recovery(context.Context, Session) (RecoveryContext, error)
	Archive(context.Context, Session, bool) error
}

type TurnJournal interface {
	Record(agent.Event) error
}

type Store struct {
	db   *sql.DB
	lock *flock.Flock
}

type Session struct {
	Workflow                                         workflow.State
	ID, Scope, Workspace, Updated, State, ExternalID string
	LastStatus, LastPrompt                           string
	History                                          []agent.Message
}

type Entry struct {
	Kind, Text, Decision string
	Covered              int `json:",omitempty"`
	Call                 *agent.ToolCall
	Result               *agent.ToolResult
	Usage                *agent.Usage
	Child                *agent.Subagent `json:",omitempty"`
}

// Scope binds restoration to the selected provider/profile/model/account
// display identity without persisting that identity or any credential.
func Scope(identity string) string {
	digest := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(digest[:])
}

func OpenUser(ctx context.Context) (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return Open(ctx, filepath.Join(dir, "your-gear", "session-store"))
}

// One live YG2 process owns this store. An OS lock is released on process
// death, allowing recovery without stealing an active session.
func Open(ctx context.Context, dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("directorio de sesiones inválido")
	}
	for _, name := range []string{"sessions.sqlite", "sessions.sqlite-wal", "sessions.sqlite-shm", "sessions.sqlite-journal", "store.lock"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			if !info.Mode().IsRegular() {
				return nil, errors.New("archivo de sesiones inválido")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	lock := flock.New(filepath.Join(dir, "store.lock"))
	ok, err := lock.TryLock()
	if err != nil || !ok {
		lock.Close()
		return nil, errors.New("el almacén de sesiones está ocupado; cerrá la otra instancia de Gear")
	}
	path := filepath.Join(dir, "sessions.sqlite")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		lock.Close()
		return nil, err
	}
	if err := f.Chmod(0600); err != nil {
		f.Close()
		lock.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		lock.Close()
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		lock.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, lock: lock}
	if err := s.initialize(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return errors.Join(s.db.Close(), s.lock.Close())
}

func (s *Store) initialize(ctx context.Context) error {
	for _, stmt := range []string{"PRAGMA busy_timeout=1500", "PRAGMA foreign_keys=ON", "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL"} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 4 {
		return errors.New("esquema de sesiones más nuevo que esta versión de Gear")
	}
	if version == 0 {
		for _, stmt := range []string{
			`CREATE TABLE sessions (
				id TEXT PRIMARY KEY, scope TEXT NOT NULL, workspace TEXT NOT NULL,
				updated TEXT NOT NULL, state TEXT NOT NULL, external_id TEXT NOT NULL DEFAULT '',
				history BLOB NOT NULL DEFAULT '[]', journal_bytes INTEGER NOT NULL DEFAULT 0
			)`,
			`CREATE TABLE turns (
				id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
				started TEXT NOT NULL, status TEXT NOT NULL, prompt TEXT NOT NULL
			)`,
			`CREATE TABLE events (
				turn_id TEXT NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
				seq INTEGER NOT NULL, kind TEXT NOT NULL, payload BLOB NOT NULL,
				PRIMARY KEY(turn_id, seq)
			)`,
			"CREATE INDEX sessions_scope ON sessions(scope, updated)",
			"CREATE INDEX turns_session ON turns(session_id, started)",
			"PRAGMA user_version=1",
		} {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
	}
	if version < 2 {
		if _, err := tx.ExecContext(ctx, "CREATE TABLE context_settings (scope TEXT PRIMARY KEY, auto_compact INTEGER NOT NULL CHECK(auto_compact IN (0,1)))"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=2"); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err := tx.ExecContext(ctx, "ALTER TABLE sessions ADD COLUMN workflow BLOB"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE sessions ADD COLUMN benchmark BLOB"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=3"); err != nil {
			return err
		}
	}
	if version < 4 {
		if _, err := tx.ExecContext(ctx, "ALTER TABLE events ADD COLUMN metric BLOB"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=4"); err != nil {
			return err
		}
	}
	// The OS lock establishes that no other Gear process owns these turns.
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET state='review' WHERE state='running'"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE turns SET status='interrupted' WHERE status='running'"); err != nil {
		return err
	}
	return tx.Commit()
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (s *Store) Create(ctx context.Context, scope, workspace string) (Session, error) {
	row := Session{ID: rand.Text(), Scope: scope, Workspace: workspace, Updated: now(), State: "ready"}
	res, err := s.db.ExecContext(ctx, "INSERT INTO sessions(id,scope,workspace,updated,state) SELECT ?,?,?,?,? WHERE (SELECT count(*) FROM sessions) < ?", row.ID, scope, workspace, row.Updated, row.State, maxSessions)
	if err != nil {
		return Session{}, err
	}
	if err := changed(res); err != nil {
		return Session{}, errors.New("límite de sesiones alcanzado; eliminá una sesión")
	}
	return row, nil
}

func (s *Store) List(ctx context.Context, scope string) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT s.id,s.workspace,s.updated,s.state,coalesce(t.status,''),coalesce(substr(t.prompt,1,160),'') FROM sessions s LEFT JOIN turns t ON t.id=(SELECT id FROM turns WHERE session_id=s.id ORDER BY started DESC,id DESC LIMIT 1) WHERE s.scope=? ORDER BY CASE WHEN s.state IN ('review','recovering') THEN 0 WHEN s.state='archived' THEN 2 ELSE 1 END,s.updated DESC,s.id LIMIT ?", scope, maxSessions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Session
	for rows.Next() {
		item := Session{Scope: scope}
		if err := rows.Scan(&item.ID, &item.Workspace, &item.Updated, &item.State, &item.LastStatus, &item.LastPrompt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) Load(ctx context.Context, scope, id string) (Session, error) {
	item := Session{ID: id, Scope: scope}
	var history []byte
	err := s.db.QueryRowContext(ctx, "SELECT s.workspace,s.updated,s.state,s.external_id,s.history,coalesce(t.status,''),coalesce(substr(t.prompt,1,160),'') FROM sessions s LEFT JOIN turns t ON t.id=(SELECT id FROM turns WHERE session_id=s.id ORDER BY started DESC,id DESC LIMIT 1) WHERE s.id=? AND s.scope=?", id, scope).Scan(&item.Workspace, &item.Updated, &item.State, &item.ExternalID, &history, &item.LastStatus, &item.LastPrompt)
	if err != nil {
		return Session{}, err
	}
	if len(history) > maxHistory || json.Unmarshal(history, &item.History) != nil || agent.ValidateMessages(item.History) != nil {
		return Session{}, errors.New("historial de sesión inválido")
	}
	var data []byte
	if err := s.db.QueryRowContext(ctx, "SELECT workflow FROM sessions WHERE id=? AND scope=?", id, scope).Scan(&data); err != nil {
		return Session{}, err
	}
	if len(data) > 0 && json.Unmarshal(data, &item.Workflow) != nil {
		return Session{}, errors.New("flujo de sesión inválido")
	}
	return item, nil
}

// LinkMemory records the last confirmed YTK session for this exact local
// identity. The inverse association lives on each curated note in YTK.
func (s *Store) LinkMemory(ctx context.Context, scope, id, workspace, external string) error {
	if external == "" || len(external) > 100 || workspace == "" {
		return errors.New("referencia externa inválida")
	}
	res, err := s.db.ExecContext(ctx, "UPDATE sessions SET external_id=? WHERE scope=? AND id=? AND workspace=? AND state='ready'", external, scope, id, workspace)
	if err != nil {
		return err
	}
	return changed(res)
}

func (s *Store) SaveWorkflow(ctx context.Context, scope, id string, state workflow.State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	var sample []byte
	if state.Benchmark != "" && state.Verdict != "" {
		state.Task, state.Plan, state.Directory = "", "", ""
		sample, err = json.Marshal(state)
		if err != nil {
			return err
		}
	}
	res, err := s.db.ExecContext(ctx, "UPDATE sessions SET workflow=?,benchmark=coalesce(?,benchmark),updated=? WHERE scope=? AND id=? AND state='ready'", data, sample, now(), scope, id)
	if err != nil {
		return err
	}
	return changed(res)
}

func (s *Store) Samples(ctx context.Context, scope, benchmark string) ([]workflow.State, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT benchmark FROM sessions WHERE scope=? AND benchmark IS NOT NULL", scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []workflow.State
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var sample workflow.State
		if err := json.Unmarshal(raw, &sample); err != nil {
			return nil, err
		}
		if sample.Benchmark == benchmark {
			samples = append(samples, sample)
		}
	}
	return samples, rows.Err()
}

func changed(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("estado de sesión no válido para la operación")
	}
	return nil
}

func (s *Store) Begin(ctx context.Context, item Session, prompt string) (TurnJournal, error) {
	if len(prompt) > 16<<10 {
		return nil, errors.New("prompt demasiado grande")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE sessions SET state='running',updated=? WHERE id=? AND scope=? AND state IN ('ready','recovering') AND length(history)<? AND journal_bytes<?", now(), item.ID, item.Scope, maxHistory, maxJournal)
	if err != nil {
		return nil, err
	}
	if err := changed(res); err != nil {
		return nil, errors.New("sesión no disponible o límite de almacenamiento alcanzado; usá /new o eliminá una sesión")
	}
	id := rand.Text()
	if _, err := tx.ExecContext(ctx, "INSERT INTO turns(id,session_id,started,status,prompt) VALUES(?,?,?,'running',?)", id, item.ID, now(), prompt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Journal{store: s, sessionID: item.ID, turnID: id, start: time.Now()}, nil
}

type Journal struct {
	start             time.Time
	projector         telemetry.Projector
	run               *workflow.Run
	store             *Store
	sessionID, turnID string
}

func (j *Journal) Observe(meta telemetry.Metadata) { j.projector.Meta = meta }

func (j *Journal) Track(run *workflow.Run) { j.run = run }

// Record is called synchronously by the agent before publishing events and
// especially before starting approved effects. Never use UI delivery as a
// durability boundary. Cancellation still permits a bounded final write.
func (j *Journal) Record(event agent.Event) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var metric []byte
	if data := j.projector.Project(event, time.Since(j.start).Milliseconds(), j.turnID); data != nil {
		var err error
		metric, err = json.Marshal(data)
		if err != nil {
			return err
		}
	}
	entry := Entry{Child: event.Child, Kind: string(event.Kind), Text: event.Text, Decision: event.Decision, Call: event.Call, Result: event.Result, Usage: event.Usage, Covered: event.Covered}
	if event.Approval != nil {
		entry.Text = event.Approval.Preview
	}
	if event.Err != nil {
		entry.Text = "El turno falló; consultar diagnóstico local."
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	tx, err := j.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE sessions SET journal_bytes=journal_bytes+?,updated=? WHERE id=? AND state='running' AND journal_bytes+?<=?", len(payload)+len(metric), now(), j.sessionID, len(payload)+len(metric), maxJournal)
	if err != nil {
		return err
	}
	if err := changed(res); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO events(turn_id,seq,kind,payload,metric) VALUES(?,?,?,?,?)", j.turnID, event.Sequence, event.Kind, payload, metric); err != nil {
		return err
	}
	switch event.Kind {
	case agent.TurnCompleted:
		if err := agent.ValidateMessages(event.History); err != nil {
			return err
		}
		history, err := json.Marshal(event.History)
		if err != nil || len(history) > maxHistory {
			return errors.New("límite de historial alcanzado")
		}
		var data []byte
		if j.run != nil {
			data, err = json.Marshal(j.run.State)
			if err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET history=?,workflow=?,state='ready' WHERE id=?", history, data, j.sessionID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE turns SET status='completed' WHERE id=?", j.turnID)
		if err != nil {
			return err
		}
	case agent.TurnFailed, agent.TurnCancelled:
		// Preserve the last complete conversation, and require explicit
		// reconciliation before sending another prompt.
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET state='review' WHERE id=?", j.sessionID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE turns SET status=? WHERE id=?", string(event.Kind), j.turnID)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Review(ctx context.Context, item Session) error {
	res, err := s.db.ExecContext(ctx, "UPDATE sessions SET state='recovering',updated=? WHERE id=? AND scope=? AND state='review'", now(), item.ID, item.Scope)
	if err != nil {
		return err
	}
	return changed(res)
}

func (s *Store) Delete(ctx context.Context, item Session) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id=? AND scope=? AND state!='running'", item.ID, item.Scope)
	if err != nil {
		return err
	}
	return changed(res)
}

// Inspection returns a bounded human-readable report of the most recent turn.
// The durable journal retains all events within its per-session budget.
func (s *Store) Inspect(ctx context.Context, item Session) (string, error) {
	var turn, prompt, status string
	err := s.db.QueryRowContext(ctx, "SELECT id,prompt,status FROM turns WHERE session_id=? AND EXISTS(SELECT 1 FROM sessions WHERE id=? AND scope=?) ORDER BY started DESC,id DESC LIMIT 1", item.ID, item.ID, item.Scope).Scan(&turn, &prompt, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return "Sin turnos registrados.", nil
	}
	if err != nil {
		return "", err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT kind,payload FROM events WHERE turn_id=? ORDER BY seq", turn)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out strings.Builder
	fmt.Fprintf(&out, "Último turno: %s\nPrompt: %q\n", status, prompt)
	pending := make(map[string]string)
	var partial strings.Builder
	for rows.Next() {
		var kind string
		var data []byte
		if err := rows.Scan(&kind, &data); err != nil {
			return "", err
		}
		var e Entry
		if err := json.Unmarshal(data, &e); err != nil {
			return "", err
		}
		if e.Child != nil {
			fmt.Fprintf(&out, "%s %s #%d", kind, e.Child.Role, e.Child.ID)
			if e.Usage != nil {
				fmt.Fprintf(&out, " · tokens %d entrada / %d salida", e.Usage.InputTokens, e.Usage.OutputTokens)
			}
			out.WriteByte('\n')
			continue
		}
		if kind == string(agent.ModelDelta) {
			if partial.Len() < 8192 {
				partial.WriteString(e.Text[:min(len(e.Text), 8192-partial.Len())])
			}
			continue
		}
		if kind == string(agent.ToolExecuting) && e.Call != nil {
			pending[e.Call.ID] = e.Call.Name
		}
		if kind == string(agent.ToolCompleted) && e.Result != nil {
			if !e.Result.Failed {
				delete(pending, e.Result.CallID)
			}
		}
		if e.Call != nil {
			fmt.Fprintf(&out, "%s %s [%s] %s\n", kind, e.Call.Name, e.Call.ID, e.Decision)
			if kind == string(agent.ToolExecuting) {
				fmt.Fprintf(&out, "Argumentos: %s\n", e.Call.Arguments)
			}
		} else if e.Result != nil {
			fmt.Fprintf(&out, "%s [%s] error=%t\nResultado: %q\n", kind, e.Result.CallID, e.Result.Failed, e.Result.Output[:min(len(e.Result.Output), 2048)])
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if status != "completed" && partial.Len() != 0 {
		fmt.Fprintf(&out, "Respuesta parcial (hasta 8 KiB): %q\n", partial.String())
	}
	for id, name := range pending {
		fmt.Fprintf(&out, "EFECTO INCIERTO: %s [%s]; verificar antes de continuar.\n", name, id)
	}
	out.WriteString("La ausencia de un efecto incierto no implica rollback. Revisá el proyecto y resultados antes de continuar.")
	return out.String(), nil
}

func (s *Store) Diagnostic(ctx context.Context) error {
	var result string
	if err := s.db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("SQLite informó un error de integridad")
	}
	return nil
}
