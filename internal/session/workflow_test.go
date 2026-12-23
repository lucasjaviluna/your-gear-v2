package session

import (
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

func TestMigrateV2Workflow(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	scope := Scope("profile-a")
	var id string
	func() {
		store, err := Open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		item, err := store.Create(ctx, scope, "/project")
		if err != nil {
			t.Fatal(err)
		}
		id = item.ID
		journal, err := store.Begin(ctx, item, "hello")
		if err != nil {
			t.Fatal(err)
		}
		history := []agent.Message{{Role: agent.User, Text: "hello"}, {Role: agent.Assistant, Text: "world"}}
		if err := journal.Record(agent.Event{Sequence: 1, Kind: agent.TurnCompleted, History: history}); err != nil {
			t.Fatal(err)
		}
		if err := store.SetAutoCompact(ctx, scope, false); err != nil {
			t.Fatal(err)
		}
		// Recreate the v2 layout in the temporary database with a committed turn.
		for _, stmt := range []string{
			"ALTER TABLE events DROP COLUMN metric",
			"ALTER TABLE sessions DROP COLUMN benchmark",
			"ALTER TABLE sessions DROP COLUMN workflow",
			"PRAGMA user_version=2",
		} {
			if _, err := store.db.ExecContext(ctx, stmt); err != nil {
				t.Fatal(err)
			}
		}
	}()

	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var version int
	if err := store.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Fatalf("version %d: %v", version, err)
	}
	item, err := store.Load(ctx, scope, id)
	if err != nil || item.State != "ready" || item.Workspace != "/project" || len(item.History) != 2 || item.History[1].Text != "world" || item.Workflow.Last() != "" {
		t.Fatalf("invalid migrated session: %+v %v", item, err)
	}
	if enabled, err := store.AutoCompact(ctx, scope); err != nil || enabled {
		t.Fatalf("lost v2 preference: %t %v", enabled, err)
	}
	state := workflow.State{Plan: "edited", Revision: 2, Steps: []workflow.Trace{{Stage: workflow.Spec}}}
	if err := store.SaveWorkflow(ctx, Scope("profile-b"), id, state); err == nil {
		t.Fatal("another profile updated the workflow")
	}
	if err := store.SaveWorkflow(ctx, scope, id, state); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(ctx, scope, id)
	if err != nil || got.Workflow.Plan != state.Plan || got.Workflow.Revision != 2 || len(got.History) != 2 {
		t.Fatalf("workflow after migration: %+v %v", got, err)
	}
	if samples, err := store.Samples(ctx, scope, "v1/bugfix"); err != nil || len(samples) != 0 {
		t.Fatalf("unexpected samples: %+v %v", samples, err)
	}
}

func TestBenchmarkSampleIsolationAndReplacement(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	item, err := store.Create(ctx, Scope("profile-a"), "/project")
	if err != nil {
		t.Fatal(err)
	}
	s := workflow.State{
		Task:      "private task",
		Directory: "private dir",
		Plan:      "private plan",
		Benchmark: "v1/bugfix",
		Steps:     []workflow.Trace{{Stage: workflow.Direct, Millis: 35}},
	}
	samples := func(scope, benchmark string) []workflow.State {
		t.Helper()
		rows, err := store.Samples(ctx, scope, benchmark)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	for _, verdict := range []string{"", "fail", "pass"} {
		s.Verdict = verdict
		if err := store.SaveWorkflow(ctx, item.Scope, item.ID, s); err != nil {
			t.Fatal(err)
		}
		rows := samples(item.Scope, s.Benchmark)
		if verdict == "" {
			if len(rows) != 0 {
				t.Fatal("unrated sample included")
			}
			continue
		}
		if len(rows) != 1 || rows[0].Verdict != verdict || rows[0].Last() != workflow.Direct || rows[0].Steps[0].Millis != 35 {
			t.Fatalf("incorrect sample: %+v", rows)
		}
		if rows[0].Task != "" || rows[0].Directory != "" || rows[0].Plan != "" {
			t.Fatal("sample contains task content")
		}
	}
	if len(samples(Scope("profile-b"), s.Benchmark)) != 0 || len(samples(item.Scope, "v1/tests")) != 0 {
		t.Fatal("sample crossed profile or case boundary")
	}
	if err := store.Delete(ctx, item); err != nil {
		t.Fatal(err)
	}
	if len(samples(item.Scope, s.Benchmark)) != 0 {
		t.Fatal("sample survived session deletion")
	}
}
