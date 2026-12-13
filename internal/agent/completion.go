package agent

import (
	"context"
	"errors"
)

// ErrCheckpoint deliberately does not expose paths or sensitive SQL errors.
var ErrCheckpoint = errors.New("falló la persistencia; revisá la sesión antes de continuar")

// Completion is closed only after final recording and runtime cleanup.
// Wait is safe to call repeatedly, including after the event consumer exits.
type Completion struct {
	done chan struct{}
	err  error // written by the worker before closing done
}

func (c *Completion) Done() <-chan struct{} { return c.done }

func (c *Completion) Wait(ctx context.Context) error {
	select {
	case <-c.done:
		return c.err
	default:
	}
	select {
	case <-c.done:
		return c.err
	case <-ctx.Done():
		return ctx.Err()
	}
}
