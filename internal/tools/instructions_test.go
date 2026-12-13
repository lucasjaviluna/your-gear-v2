package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectInstructionsFollowSelectedDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"src", "other"} {
		if err := os.Mkdir(filepath.Join(dir, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{"AGENTS.md": "root-rule", "src/AGENTS.md": "src-rule", "other/AGENTS.md": "other-rule"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	workspace, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := workspace.ProjectInstructions(t.Context(), "src")
	if err != nil || !strings.Contains(got, "root-rule") || strings.Index(got, "src-rule") <= strings.Index(got, "root-rule") || strings.Contains(got, "other-rule") {
		t.Fatalf("unexpected scoped instructions: %q (%v)", got, err)
	}
	if _, err := workspace.ProjectInstructions(t.Context(), "../other"); err == nil {
		t.Fatal("accepted a directory outside the workspace")
	}
}
