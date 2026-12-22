package memory

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This is the only test that downloads and executes an approved release.
func TestSignedYTK(t *testing.T) {
	if os.Getenv("GEAR_TEST_SIGNED_YTK") != "1" {
		t.Skip("set GEAR_TEST_SIGNED_YTK=1 to test the signed release")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := Project{Root: root, Workspace: t.TempDir(), Scope: "test-profile"}
	if err := p.Install(ctx); err != nil {
		t.Fatal("install:", err)
	}
	activate := func(action string) Config {
		t.Helper()
		proposal, err := p.Preview()
		if err != nil || proposal.Action != action {
			t.Fatalf("preview %s: %+v %v", action, proposal, err)
		}
		if err := p.Enable(ctx, proposal); err != nil {
			t.Fatal("enable:", err)
		}
		cfg, err := p.Load()
		if err != nil || !cfg.Enabled {
			t.Fatalf("configuration: %+v %v", cfg, err)
		}
		return cfg
	}
	initial := activate("create")
	y := YTK{Config: initial}
	note := Note{Type: "decision", Title: "Facturación", Content: "Usar importes en centavos", Session: "synthetic"}
	if id, err := y.Save(ctx, note); err != nil || id == "" {
		t.Fatal("save:", id, err)
	}
	if err := p.Disable(); err != nil {
		t.Fatal(err)
	}
	if off, err := p.Load(); err != nil || off.Enabled || off.Database != initial.Database {
		t.Fatal("disabled:", off, err)
	}
	restored := activate("reuse")
	if restored != initial {
		t.Fatal("reactivation changed storage")
	}
	y = YTK{Config: restored}
	rows, err := y.Retrieve(ctx, "centavos")
	if err != nil || len(rows) != 1 || rows[0].Content != note.Content {
		t.Fatalf("retrieve after restart: %+v %v", rows, err)
	}
	other := p
	other.Scope = "other-profile"
	if cfg, err := other.Load(); err != nil || cfg.Enabled {
		t.Fatal("activation leaked into another profile")
	}
	other.Workspace = t.TempDir()
	q, err := other.Preview()
	if err != nil || q.Action != "create" || q.Database == initial.Database {
		t.Fatal("workspace isolation:", q, err)
	}
}
