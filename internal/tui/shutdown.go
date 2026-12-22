package tui

import (
	"context"
	"errors"
	"io"
	"time"
)

// Allow cooperative tools (including exec.WaitDelay) and the final bounded
// SQLite transaction to finish. Do not release the process lock early.
const shutdownTimeout = 10 * time.Second

func closeAfterRun(m *chat, store io.Closer, runErr error) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return finishShutdown(ctx, m, store, runErr)
}

func finishShutdown(ctx context.Context, m *chat, store io.Closer, runErr error) error {
	if m != nil {
		m.cancelExtension()
		m.cancelMemory()
		m.dismissReview()
		if m.cancel != nil {
			m.cancel()
		}
		if m.completion != nil {
			err := m.completion.Wait(ctx)
			select {
			case <-m.completion.Done():
				// No recorder can still be running. Even a failed final
				// checkpoint leaves previous transactions recoverable.
				runErr = errors.Join(runErr, m.completion.Wait(context.Background()))
			default:
				// The CLI exits with an error. Keep the DB and exclusive
				// lock until process termination; never close under a worker.
				return errors.Join(runErr, err, errors.New("cierre no confirmado; se conservaron los checkpoints previos, revisá la sesión al reiniciar"))
			}
		}
	}
	return errors.Join(runErr, store.Close())
}
