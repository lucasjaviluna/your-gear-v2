package session

import "testing"

func TestLinkMemoryIsBoundToReadyWorkspaceAndScope(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	item, err := s.Create(ctx, Scope("profile"), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if s.LinkMemory(ctx, Scope("other"), item.ID, item.Workspace, "wrong") == nil ||
		s.LinkMemory(ctx, item.Scope, item.ID, "other", "wrong") == nil {
		t.Fatal("linked the wrong workspace or identity")
	}
	if err := s.LinkMemory(ctx, item.Scope, item.ID, item.Workspace, "confirmed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, item, "task"); err != nil {
		t.Fatal(err)
	}
	if s.LinkMemory(ctx, item.Scope, item.ID, item.Workspace, "busy") == nil {
		t.Fatal("linked a running session")
	}
	if got, err := s.Load(ctx, item.Scope, item.ID); err != nil || got.ExternalID != "confirmed" {
		t.Fatalf("last confirmed association: %+v %v", got, err)
	}
}
