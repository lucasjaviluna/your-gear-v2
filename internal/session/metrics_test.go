package session

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/telemetry"
)

func TestMetricsV3MigrationIsolationAndRecovery(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := s.Create(ctx, Scope("private-profile"), "private-workspace")
	if err != nil {
		t.Fatal(err)
	}
	begin := func() TurnJournal {
		j, err := s.Begin(ctx, item, "private-prompt")
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	record := func(j TurnJournal, kinds ...agent.EventKind) {
		for i, k := range kinds {
			e := agent.Event{Sequence: uint64(i + 1), Kind: k, Text: "private-content", History: []agent.Message{{Role: agent.User, Text: "private-prompt"}, {Role: agent.Assistant, Text: "private-content"}}}
			if err := j.Record(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	reopen := func() {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		s, err = Open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() { s.Close() }()
	record(begin(), agent.TurnStarted, agent.ModelDelta, agent.TurnCompleted)
	for _, sql := range []string{"ALTER TABLE events DROP COLUMN metric", "PRAGMA user_version=3"} {
		if _, err := s.db.ExecContext(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	reopen()
	got, err := s.Load(ctx, item.Scope, item.ID)
	if err != nil || len(got.History) != 2 || got.History[1].Text != "private-content" {
		t.Fatalf("migration %v %+v", err, got)
	}
	j := begin()
	j.(*Journal).Observe(telemetry.Metadata{Provider: "ollama", Model: "private-model", Stage: "workspace"})
	record(j, agent.TurnStarted, agent.ModelRequested, agent.ModelDelta)
	reopen()
	if _, err := s.Metrics(ctx, Scope("other"), item.ID); err == nil {
		t.Fatal("another profile got a report")
	}
	r, err := s.Metrics(ctx, item.Scope, item.ID)
	if err != nil || r.Unmeasured != 1 || r.Summary.Interrupted != 1 || r.Summary.Measured != 0 || r.Summary.Requests != 1 || len(r.Turns) != 1 || r.Turns[0].Provider != "ollama" {
		t.Fatalf("recovery report %+v %v", r, err)
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), "private-") || strings.Contains(string(raw), item.ID) {
		t.Fatal("leak")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE events SET metric='{"kind":"private-secret"}' WHERE metric IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Metrics(ctx, item.Scope, item.ID); err == nil {
		t.Fatal("unsafe event returned")
	}
	if err := s.Delete(ctx, item); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM events").Scan(&n); err != nil || n != 0 {
		t.Fatalf("orphaned data %v %d", err, n)
	}
}

func TestMetricsWindow(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	item, err := s.Create(ctx, Scope("test"), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.ExecContext(ctx, `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<101)
	INSERT INTO turns(id,session_id,started,status,prompt) SELECT printf('%03d',x),?,printf('%03d',x),'completed','' FROM n`, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Metrics(ctx, item.Scope, item.ID)
	if err != nil || !r.Truncated || r.Unmeasured != 100 {
		t.Fatalf("window %+v %v", r, err)
	}
}

// Measure a whole recorded stream on the local filesystem. Session creation
// and deletion are outside the measured interval. No provider or network.
func BenchmarkJournalStream(b *testing.B) {
	ctx := b.Context()
	store, err := Open(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	for _, chunks := range []int{1, 100} {
		b.Run(fmt.Sprintf("%d_chunks", chunks), func(b *testing.B) {
			b.StopTimer()
			for range b.N {
				item, err := store.Create(ctx, Scope("bench"), "")
				if err != nil {
					b.Fatal(err)
				}
				j, err := store.Begin(ctx, item, "test")
				if err != nil {
					b.Fatal(err)
				}
				seq := uint64(0)
				add := func(e agent.Event) {
					seq++
					e.Sequence = seq
					if err := j.Record(e); err != nil {
						b.Fatal(err)
					}
				}
				b.StartTimer()
				add(agent.Event{Kind: agent.TurnStarted})
				add(agent.Event{Kind: agent.ModelRequested})
				for range chunks {
					add(agent.Event{Kind: agent.ModelDelta, Text: "x"})
				}
				add(agent.Event{Kind: agent.ModelCompleted})
				add(agent.Event{Kind: agent.TurnCompleted, History: []agent.Message{{Role: agent.User, Text: "test"}, {Role: agent.Assistant, Text: strings.Repeat("x", chunks)}}})
				b.StopTimer()
				if err := store.Delete(ctx, item); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
