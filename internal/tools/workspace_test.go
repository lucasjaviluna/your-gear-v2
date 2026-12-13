package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) *Workspace {
	t.Helper()
	w, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func put(t *testing.T, w *Workspace, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(w.Path(), name), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReadListSearchAndDeniedPaths(t *testing.T) {
	w := fixture(t)
	put(t, w, "main.go", "package main\nneedle\n")
	put(t, w, ".env", "needle secret")
	put(t, w, "binary", "\x00")
	put(t, w, "large", strings.Repeat("x", fileLimit+1))
	if got, err := w.Read(t.Context(), "main.go"); err != nil || !strings.Contains(got, "needle") {
		t.Fatalf("read: %q %v", got, err)
	}
	if got, err := w.List(t.Context(), "."); err != nil || !strings.Contains(got, "main.go") || strings.Contains(got, ".env") {
		t.Fatalf("list: %q %v", got, err)
	}
	if got, err := w.Search(t.Context(), ".", "needle"); err != nil || !strings.Contains(got, "main.go") || strings.Contains(got, "secret") {
		t.Fatalf("search: %q %v", got, err)
	}
	for _, name := range []string{"../outside", "sub/../main.go", "/etc/passwd", "C:/file", "sub\\file", ".env", "nested/.git/config", "NUL.txt", "main.go:stream", "binary", "large"} {
		if _, err := w.Read(t.Context(), name); err == nil {
			t.Errorf("unexpected read: %q", name)
		}
	}
}

func TestSymlinkCannotEscape(t *testing.T) {
	w := fixture(t)
	outside := t.TempDir()
	target := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(target, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(w.Path(), "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := w.Read(t.Context(), "link/secret.txt"); err == nil {
		t.Fatal("symlink read succeeded")
	}
	if _, err := w.PrepareChange(t.Context(), "link/secret.txt", "changed", nil); err == nil {
		t.Fatal("symlink write prepared")
	}
	if got, err := w.Search(t.Context(), ".", "secret"); err != nil || strings.Contains(got, "secret") {
		t.Fatalf("symlink search: %q %v", got, err)
	}
}

func TestPrepareChangeAndStaleSnapshot(t *testing.T) {
	w := fixture(t)
	ctx := t.Context()
	put(t, w, "existing.txt", "before\n")
	old := "before"
	change, err := w.PrepareChange(ctx, "existing.txt", "after", &old)
	if err != nil || !strings.Contains(change.Preview, "- \"before\\n\"") || !strings.Contains(change.Preview, "+ \"after\\n\"") {
		t.Fatalf("diff: %q %v", change.Preview, err)
	}
	if got, _ := w.Read(ctx, "existing.txt"); got != "before\n" {
		t.Fatal("prepare modified file")
	}
	put(t, w, "existing.txt", "external\n")
	if _, err := change.Run(ctx); err == nil {
		t.Fatal("stale approval applied")
	}
	if got, _ := w.Read(ctx, "existing.txt"); got != "external\n" {
		t.Fatal("external changes lost")
	}
	old = "external"
	change, err = w.PrepareChange(ctx, "existing.txt", "after", &old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := change.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.Read(ctx, "existing.txt"); got != "after\n" {
		t.Fatalf("edit result: %q", got)
	}
	create, err := w.PrepareChange(ctx, "new.txt", "new", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.Path(), "new.txt")); !os.IsNotExist(err) {
		t.Fatal("file created before approval")
	}
	if _, err := create.Run(ctx); err != nil {
		t.Fatal(err)
	}
	put(t, w, "duplicate", "xx")
	old = "x"
	if _, err := w.PrepareChange(ctx, "duplicate", "y", &old); err == nil {
		t.Fatal("ambiguous edit accepted")
	}
}

func TestRegistryAndStrictArguments(t *testing.T) {
	w := fixture(t)
	if len(w.Registry(false)) != 5 || len(w.Registry(true)) != 6 {
		t.Fatal("unexpected registry")
	}
	read := w.Registry(false)[0]
	for _, raw := range []string{`{"path":null}`, `{"path":"a","path":"b"}`, `{"path":"a","extra":"x"}`, `{"path":"../a"}`, `[]`} {
		if read.Validate(json.RawMessage(raw)) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
