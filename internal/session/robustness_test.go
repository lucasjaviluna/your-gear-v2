package session

import (
	"context"
	"sync"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestConcurrentBeginHasOneOwner(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	item, err := s.Create(t.Context(), Scope("x"), "")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan TurnJournal, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, e := s.Begin(context.Background(), item, "task")
			if e == nil {
				results <- j
			}
		}()
	}
	wg.Wait()
	close(results)
	count := 0
	for j := range results {
		count++
		if err := j.Record(agent.Event{Sequence: 1, Kind: agent.TurnCancelled}); err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("got %d concurrent owners", count)
	}
}
