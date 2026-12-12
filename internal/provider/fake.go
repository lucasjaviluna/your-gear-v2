package provider

import (
	"context"
	"time"
)

// Event carries a text delta or a terminal error. Closing the stream
// without an error signals completion.
type Event struct {
	Text string
	Err  error
}

// Fake streams a deterministic response locally.
type Fake struct {
	Delay time.Duration
}

func (f Fake) Stream(ctx context.Context, prompt string) <-chan Event {
	events := make(chan Event)
	go func() {
		defer close(events)
		for _, text := range []string{
			"Recibí tu mensaje: ",
			prompt,
			"\n",
			"Esta respuesta ",
			"proviene del proveedor simulado.",
		} {
			timer := time.NewTimer(f.Delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			select {
			case <-ctx.Done():
				return
			case events <- Event{Text: text}:
			}
		}
	}()
	return events
}
