package session

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestStoreReopenAndScope(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Create(ctx, Scope("profile-a"), "/project")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := store.Begin(ctx, item, "hello")
	if err != nil {
		t.Fatal(err)
	}
	history := []agent.Message{{Role: agent.User, Text: "hello"}, {Role: agent.Assistant, Text: "world"}}
	if err := journal.Record(agent.Event{Sequence: 1, Kind: agent.TurnCompleted, History: history}); err != nil {
		t.Fatal(err)
	}
	journal, err = store.Begin(ctx, item, "continue")
	if err != nil {
		t.Fatal(err)
	}
	if err := journal.Record(agent.Event{Sequence: 1, Kind: agent.ContextCompacted, Text: "hello / world", Covered: 2}); err != nil {
		t.Fatal(err)
	}
	history = append(history, agent.Message{Role: agent.User, Text: "continue"}, agent.Message{Role: agent.Assistant, Text: "done"})
	if err := journal.Record(agent.Event{Sequence: 2, Kind: agent.TurnCompleted, History: history}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetAutoCompact(ctx, item.Scope, false); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(ctx, dir); err == nil {
		other.Close()
		t.Fatal("second process acquired live store")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	loaded, err := store.Load(ctx, item.Scope, item.ID)
	if err != nil || loaded.State != "ready" || len(loaded.History) != 4 || loaded.History[1].Text != "world" {
		t.Fatalf("restore: %+v %v", loaded, err)
	}
	if summary, err := store.ContextSummary(ctx, loaded); err != nil || summary.Covered != 2 || summary.Text != "hello / world" {
		t.Fatalf("summary after reopening: %+v %v", summary, err)
	}
	if enabled, err := store.AutoCompact(ctx, loaded.Scope); err != nil || enabled {
		t.Fatalf("preference after reopening: %t %v", enabled, err)
	}
	if enabled, err := store.AutoCompact(ctx, Scope("profile-b")); err != nil || !enabled {
		t.Fatalf("preference leaked to another scope: %t %v", enabled, err)
	}
	if _, err := store.Load(ctx, Scope("profile-b"), item.ID); err == nil {
		t.Fatal("cross-scope load")
	}
	if rows, err := store.List(ctx, Scope("profile-b")); err != nil || len(rows) != 0 {
		t.Fatal("cross-scope list")
	}
	if err := store.Diagnostic(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, loaded); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(ctx, item.Scope, item.ID); err == nil {
		t.Fatal("deleted session still exists")
	}
}

func TestInterruptedEffectRequiresReview(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Create(ctx, Scope("fake"), "/project")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := store.Begin(ctx, item, "write")
	if err != nil {
		t.Fatal(err)
	}
	call := &agent.ToolCall{ID: "one", Name: "write_file", Arguments: []byte(`{"path":"x"}`)}
	for _, event := range []agent.Event{
		{Sequence: 1, Kind: agent.ToolRequested, Call: call},
		{Sequence: 2, Kind: agent.ToolDecision, Call: call, Decision: "approved"},
		{Sequence: 3, Kind: agent.ToolExecuting, Call: call},
	} {
		if err := journal.Record(event); err != nil {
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
	item, err = store.Load(ctx, item.Scope, item.ID)
	if err != nil || item.State != "review" || len(item.History) != 0 {
		t.Fatalf("unexpected recovered state: %+v %v", item, err)
	}
	if _, err := store.Begin(ctx, item, "retry"); err == nil {
		t.Fatal("interrupted session accepted a turn without review")
	}
	report, err := store.Inspect(ctx, item)
	if err != nil || !strings.Contains(report, "EFECTO INCIERTO: write_file") || !strings.Contains(report, "approved") {
		t.Fatalf("missing evidence: %q %v", report, err)
	}
	if err := store.Review(ctx, item); err != nil {
		t.Fatal(err)
	}
	next, err := store.Begin(ctx, item, "verified manually")
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Record(agent.Event{Sequence: 1, Kind: agent.TurnFailed, Err: errors.New("failure")}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Begin(ctx, item, "again"); err == nil {
		t.Fatal("failed turn did not require review")
	}
}
