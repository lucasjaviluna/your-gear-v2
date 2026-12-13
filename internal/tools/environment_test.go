package tools

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentContextPrivacyAndCapabilities(t *testing.T) {
	private := filepath.Join(t.TempDir(), "private-location", "git")
	calls := 0
	lookup := func(name string) (string, error) {
		calls++
		if name == "git" {
			return private, nil
		}
		return "", errors.New("not installed")
	}
	for _, os := range []string{"windows", "linux", "darwin"} {
		disabled := environmentContext(os, "amd64", false, lookup)
		if !strings.Contains(disabled, "OS: "+os) || !strings.Contains(disabled, "Command execution is disabled") || calls != 0 {
			t.Fatalf("incorrect disabled context: %q", disabled)
		}
		enabled := environmentContext(os, "amd64", true, lookup)
		if !strings.Contains(enabled, "Detected executable names: git.") || !strings.Contains(enabled, "no implicit shell") || strings.Contains(enabled, private) {
			t.Fatalf("incorrect enabled context: %q", enabled)
		}
		if os == "windows" && !strings.Contains(enabled, "CMD builtin") {
			t.Fatal("Windows guidance missing")
		}
		calls = 0
	}
}
