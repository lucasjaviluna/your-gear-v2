package agent

import (
	"context"
	"errors"
	"testing"
	"time"
)

type waitingSource struct{}

func (waitingSource) Stream(context.Context, []Message) <-chan TextEvent {
	return make(chan TextEvent)
}

func TestCompletionWaitsForFinalCheckpointWithoutUIConsumer(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	_, events, done := StartManagedLoop(ctx, waitingSource{}, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits(), false, "", func(event Event) error {
		if event.Kind == TurnCancelled {
			close(entered)
			<-release
		}
		return nil
	})
	if event := <-events; event.Kind != TurnStarted {
		t.Fatalf("unexpected event: %+v", event)
	}
	// Stop consuming events just as Bubble Tea would on external shutdown.
	cancel()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no cancellation checkpoint")
	}
	select {
	case <-done.Done():
		t.Fatal("worker declared complete before final checkpoint")
	default:
	}
	expired, stop := context.WithCancel(context.Background())
	stop()
	if err := done.Wait(expired); !errors.Is(err, context.Canceled) {
		t.Fatalf("wait did not honor caller cancellation: %v", err)
	}
	close(release)
	wait, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	if err := done.Wait(wait); err != nil {
		t.Fatal(err)
	}
	if err := done.Wait(wait); err != nil {
		t.Fatalf("repeated wait failed: %v", err)
	}
}

func TestCompletionReportsFailedCancellationCheckpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, events, done := StartManagedLoop(ctx, waitingSource{}, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits(), false, "", func(event Event) error {
		if event.Kind == TurnCancelled {
			return errors.New("disk full")
		}
		return nil
	})
	<-events
	cancel()
	wait, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	if err := done.Wait(wait); !errors.Is(err, ErrCheckpoint) {
		t.Fatalf("checkpoint failure lost: %v", err)
	}
}
