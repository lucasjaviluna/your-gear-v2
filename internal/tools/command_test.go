package tools

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCommandHelper(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--gear-helper" {
		return
	}
	switch os.Args[len(os.Args)-1] {
	case "spam":
		fmt.Print(strings.Repeat("x", 64<<10))
		fmt.Print(os.Getenv("GEAR_TEST_SECRET"))
	case "env":
		fmt.Print(os.Getenv("GEAR_TEST_SECRET"))
	case "sleep":
		time.Sleep(10 * time.Second)
	case "fail":
		fmt.Print("failure output")
		os.Exit(7)
	}
	os.Exit(0)
}

func TestCommandLimitsAndEnvironment(t *testing.T) {
	w := fixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEAR_TEST_SECRET", "must-not-forward")
	run := func(mode string, timeout time.Duration) (string, error) {
		return w.runCommand(t.Context(), exe, []string{"-test.run=^TestCommandHelper$", "--", "--gear-helper", mode}, timeout)
	}
	if got, err := run("spam", 8*time.Second); err != nil || len(got) > 16<<10 || !strings.Contains(got, "salida truncada") {
		t.Fatalf("output cap: bytes=%d err=%v", len(got), err)
	}
	if got, err := run("env", 8*time.Second); err != nil || strings.Contains(got, "must-not-forward") {
		t.Fatalf("env leaked: %q %v", got, err)
	}
	if got, err := run("fail", 8*time.Second); err == nil || !strings.Contains(got, "Código de salida 7") || !strings.Contains(got, "failure output") {
		t.Fatalf("failure: %q %v", got, err)
	}
	start := time.Now()
	if _, err := run("sleep", 200*time.Millisecond); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("timeout: %v", err)
	}
}
