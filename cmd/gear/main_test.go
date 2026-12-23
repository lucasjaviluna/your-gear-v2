package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestNonInteractiveCLI(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {}} {
		cmd := newCommand()
		var out bytes.Buffer
		cmd.SetArgs(args)
		cmd.SetIn(strings.NewReader(""))
		cmd.SetOut(&out)
		err := cmd.Execute()
		if len(args) == 0 {
			if err == nil || !strings.Contains(err.Error(), "terminal interactiva") || out.Len() > 0 {
				t.Fatalf("expected terminal error and no TUI output, got %v and %q", err, out.String())
			}
		} else if err != nil || !strings.Contains(out.String(), "gear") {
			t.Fatalf("expected help without a terminal, got %v and %q", err, out.String())
		}
	}
}

func TestVersionWithoutTerminal(t *testing.T) {
	cmd := newCommand()
	var out bytes.Buffer
	cmd.SetArgs([]string{"--version"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), "gear version "+version) {
		t.Fatalf("unexpected version %q: %v", out.String(), err)
	}
}
