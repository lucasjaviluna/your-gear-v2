package provider

import (
	"context"
	"testing"
	"time"
)

func TestFakeClosesWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := Fake{Delay: time.Hour}.Stream(ctx, []Message{{Role: "user", Text: "hola"}})
	cancel()

	select {
	case event, open := <-events:
		if open {
			t.Fatalf("received an event after cancellation: %+v", event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not close after cancellation")
	}
}
