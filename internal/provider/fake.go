package provider

import (
	"context"
	"time"
)

// Fake streams a deterministic response locally.
type Fake struct {
	Delay time.Duration
}

func (f Fake) Stream(ctx context.Context, messages []Message) <-chan Event {
	events := make(chan Event)
	go func() {
		defer close(events)
		if len(messages) == 0 {
			return
		}
		prompt := messages[len(messages)-1].Text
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
