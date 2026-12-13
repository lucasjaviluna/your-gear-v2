package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
)

func TestShutdownPersistsPendingApprovalWithoutUIConsumer(t *testing.T) {
	dir, workspace := t.TempDir(), t.TempDir()
	store, err := session.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := newChat(t.Context(), provider.Fake{})
	m.store = store
	m.startTurn("/workspace " + workspace)
	next := m.startTurn(`tool: write_file {"path":"must-not-exist.txt","content":"test"}`)
	for i := 0; next != nil && m.approval == nil && i < 20; i++ {
		_, next = m.Update(next())
	}
	if m.approval == nil {
		t.Fatal("no pending approval")
	}
	id, scope := m.saved.ID, m.scope()
	// Simulate the terminal having exited without draining another event.
	wait, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := finishShutdown(wait, m, store, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "must-not-exist.txt")); !os.IsNotExist(err) {
		t.Fatal("cancelled approval executed")
	}
	reopened, err := session.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	item, err := reopened.Load(t.Context(), scope, id)
	if err != nil || item.State != "review" {
		t.Fatalf("session was not preserved: %+v %v", item, err)
	}
	report, err := reopened.Inspect(t.Context(), item)
	if err != nil || !strings.Contains(report, "turn.cancelled") {
		t.Fatalf("final cancellation missing; startup recovery alone is not sufficient: %q %v", report, err)
	}
}

func TestKeyboardCancellationPersistsBeforeReturningToIdle(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEscape},
		{Code: 'c', Mod: tea.ModCtrl},
	} {
		t.Run(key.String(), func(t *testing.T) {
			store, err := session.Open(t.Context(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			m := newChat(t.Context(), provider.Fake{Delay: time.Hour})
			m.store = store
			next := m.startTurn("cancel me")
			_, next = m.Update(next()) // started
			_, cmd := m.Update(key)
			if cmd != nil || m.cancel == nil || !m.cancelling {
				t.Fatal("cancel should keep turn active until worker stops")
			}
			for i := 0; next != nil && i < 10; i++ {
				_, next = m.Update(next())
			}
			if m.cancel != nil || m.status != "Cancelado" {
				t.Fatalf("cancel did not finish: %q", m.status)
			}
			item, err := store.Load(t.Context(), m.scope(), m.saved.ID)
			if err != nil || item.State != "review" {
				t.Fatalf("not durable when UI became idle: %+v %v", item, err)
			}
			report, err := store.Inspect(t.Context(), item)
			if err != nil || !strings.Contains(report, "turn.cancelled") {
				t.Fatalf("missing cancellation: %q %v", report, err)
			}
		})
	}
}

type countingCloser struct{ count int }

func (c *countingCloser) Close() error {
	c.count++
	return nil
}

func TestShutdownTimeoutDoesNotReleaseStoreUnderWorker(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{Delay: time.Hour})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.cancel = cancel
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	_, m.events, m.completion = agent.StartManagedLoop(ctx, m.source, []agent.Message{{Role: agent.User, Text: "test"}}, nil, agent.DefaultLimits(), false, "", func(event agent.Event) error {
		if event.Kind == agent.TurnCancelled {
			close(entered)
			<-release
		}
		return nil
	})
	<-m.events
	cancel()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no pending final checkpoint")
	}
	closer := &countingCloser{}
	expired, stop := context.WithCancel(context.Background())
	stop()
	if err := finishShutdown(expired, m, closer, nil); !errors.Is(err, context.Canceled) || closer.count != 0 {
		t.Fatalf("premature close: count=%d err=%v", closer.count, err)
	}
	close(release)
	wait, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	if err := finishShutdown(wait, m, closer, nil); err != nil || closer.count != 1 {
		t.Fatalf("final close: count=%d err=%v", closer.count, err)
	}
}
