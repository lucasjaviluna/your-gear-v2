package session

import (
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestRecoveryEvidenceAcrossRestartsAndArchive(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Create(ctx, Scope("profile"), "/project")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := store.Begin(ctx, item, "Refactor the component")
	if err != nil {
		t.Fatal(err)
	}
	read := &agent.ToolCall{ID: "read", Name: "read_file", Arguments: []byte(`{"path":"component.ts"}`)}
	write := &agent.ToolCall{ID: "write", Name: "write_file", Arguments: []byte(`{"path":"component.ts","content":"change"}`)}
	events := []agent.Event{
		{Kind: agent.ToolRequested, Call: read},
		{Kind: agent.ToolCompleted, Result: &agent.ToolResult{CallID: "read", Output: "file read"}},
		{Kind: agent.ToolRequested, Call: write},
		{Kind: agent.ToolDecision, Call: write, Decision: "approved"},
		{Kind: agent.ToolExecuting, Call: write},
	}
	for i, e := range events {
		e.Sequence = uint64(i + 1)
		if err := journal.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	count, err := store.PendingCount(ctx)
	if err != nil || count != 1 {
		t.Fatalf("pending count: %d %v", count, err)
	}
	recovery, err := store.Recovery(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if recovery.Goal != "Refactor the component" || len(recovery.Turns) != 1 || len(recovery.Turns[0].Operations) != 2 {
		t.Fatalf("invalid recovery: %+v", recovery)
	}
	ops := recovery.Turns[0].Operations
	if ops[0].State != "confirmed_result" || ops[1].State != "uncertain_effect" || recovery.Turns[0].Status != "interrupted" {
		t.Fatalf("invalid operation evidence: %+v", ops)
	}
	if _, err := store.Recovery(ctx, Session{ID: item.ID, Scope: Scope("other")}); err == nil {
		t.Fatal("cross-profile recovery")
	}
	if err := store.Archive(ctx, item, true); err != nil {
		t.Fatal(err)
	}
	if count, err := store.PendingCount(ctx); err != nil || count != 0 {
		t.Fatalf("archived still pending: %d %v", count, err)
	}
	if _, err := store.Begin(ctx, item, "retry"); err == nil {
		t.Fatal("archived session allowed execution")
	}
	if err := store.Archive(ctx, item, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Review(ctx, item); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(ctx, item.Scope, item.ID)
	if err != nil || loaded.State != "recovering" {
		t.Fatalf("review not persisted: %+v %v", loaded, err)
	}
	next, err := store.Begin(ctx, loaded, "continue safely")
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Record(agent.Event{Sequence: 1, Kind: agent.TurnCancelled}); err != nil {
		t.Fatal(err)
	}
	recovery, err = store.Recovery(ctx, item)
	if err != nil || recovery.Goal != "Refactor the component" || recovery.TotalTurns != 2 {
		t.Fatalf("lost original goal: %+v %v", recovery, err)
	}
	evidence, err := recovery.Evidence()
	if err != nil || !strings.Contains(evidence, "uncertain_effect") {
		t.Fatalf("evidence: %q %v", evidence, err)
	}
}
