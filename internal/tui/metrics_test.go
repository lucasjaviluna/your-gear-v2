package tui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
	"github.com/lucasjaviluna/your-gear-v2/internal/telemetry"
)

func TestMetricsExportLocalAndExplicit(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	m.identity = "private-account"
	m.startTurn("/classify on")
	if cmd := m.startTurn("/metrics"); cmd != nil || m.review != nil || m.saved.ID != "" {
		t.Fatal("command reached classifier or created session")
	}
	if err := os.WriteFile(filepath.Join(m.workspace.Path(), "private-file"), []byte("private-content"), 0600); err != nil {
		t.Fatal(err)
	}
	finishWorkflowTurn(t, m, m.startTurn(`/delegate both tool: read_file {"path":"private-file"}`))
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	exportDir := filepath.Join(dir, "your-gear", "exports")
	for _, cmd := range []string{"/metrics", "/metrics trace", "/metrics export", "/metrics export confirm extra", "/metrics export /tmp/foo"} {
		if m.startTurn(cmd) != nil || m.review != nil || len(m.messages) != 2 {
			t.Fatal("metrics changed conversation")
		}
		if _, err := os.Stat(exportDir); !os.IsNotExist(err) {
			t.Fatalf("implicit export %s: %v", cmd, err)
		}
	}
	if !strings.Contains(m.transcript.String(), "4 consultas observadas") || !strings.Contains(m.transcript.String(), "2 herramientas") || !strings.Contains(m.transcript.String(), "/metrics export confirm") {
		t.Fatal(m.transcript.String())
	}
	m.startTurn("/metrics export confirm")
	files, err := os.ReadDir(exportDir)
	if err != nil || len(files) != 1 {
		t.Fatalf("export %v %s", err, m.status)
	}
	data, err := os.ReadFile(filepath.Join(exportDir, files[0].Name()))
	var r telemetry.Report
	if err != nil || json.Unmarshal(data, &r) != nil || r.Version != 1 || len(r.Turns) != 1 || r.Summary.Known != 0 || r.Summary.Requests != 4 || r.Summary.Calls != 2 || r.Turns[0].Stage != "delegate" || r.Turns[0].Provider != "simulator" {
		t.Fatalf("wrong report %s %v", data, err)
	}
	if strings.Contains(string(data), "private-") || strings.Contains(string(data), m.saved.ID) || strings.Contains(string(data), "tool: ") {
		t.Fatal("sensitive data exported")
	}
}

func TestMetricsClassificationBoundOnce(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	predict := m.startTurn("/classify explicame el total")
	m.Update(predict())
	m.reviewKey("1")
	finishWorkflowTurn(t, m, m.reviewKey("ctrl+y"))
	finishWorkflowTurn(t, m, m.startTurn("/direct Corregí el total"))
	m.startTurn("/metrics trace")
	if !strings.Contains(m.transcript.String(), "directo") {
		t.Fatal("no direct trace")
	}
	start := m.transcript.Len()
	m.startTurn("/metrics")
	if !strings.Contains(m.transcript.String()[start:], "3 consultas observadas") {
		t.Fatal("wrong classification count")
	}
}

type metricsSource struct {
	provider.Fake
	missingFirst bool
}

func (s metricsSource) StreamTools(_ context.Context, m []agent.Message, _ []agent.ToolSpec, _ bool) <-chan agent.TextEvent {
	out := make(chan agent.TextEvent, 2)
	defer close(out)
	if m[len(m)-1].Role == agent.User {
		var u *agent.Usage
		if !s.missingFirst {
			u = &agent.Usage{InputTokens: 8, OutputTokens: 2, CachedTokens: 4, CachedKnown: true}
		}
		out <- agent.TextEvent{Usage: u, Calls: []agent.ToolCall{{ID: "private-call", Name: "list_files", Arguments: json.RawMessage(`{"path":"."}`)}}}
	} else {
		out <- agent.TextEvent{Text: "ok", Usage: &agent.Usage{InputTokens: 11, OutputTokens: 3, CachedTokens: 2, CachedKnown: true}}
	}
	return out
}

func TestMetricsRoundsAndPartialUsage(t *testing.T) {
	for _, missing := range []bool{false, true} {
		m := memoryTestChat(t, metricsSource{missingFirst: missing})
		finishWorkflowTurn(t, m, m.startTurn("listar"))
		store := m.store.(*session.Store)
		report, err := store.Metrics(t.Context(), m.scope(), m.saved.ID)
		if err != nil || report.Summary.Requests != 2 || report.Summary.Calls != 1 || len(report.Turns) != 1 {
			t.Fatalf("invalid summary %+v %v", report.Summary, err)
		}
		s := report.Summary
		if missing {
			if s.Known != 0 || report.Turns[0].Usage != nil {
				t.Fatal("unknown round counted as zero")
			}
		} else if s.Known != 1 || s.Input != 19 || s.Output != 5 || s.Cached != 6 {
			t.Fatalf("incorrect usage: %+v", s)
		}
		trace := report.Trace("")
		if strings.Count(trace, "model.completed") != 2 || !strings.Contains(trace, "11 entrada / 3 salida") || strings.Contains(trace, "private-call") {
			t.Fatal(trace)
		}
	}
}
