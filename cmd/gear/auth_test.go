package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

type testKeyring struct {
	values map[string]string
	calls  []string
}

func (s *testKeyring) Get(id string) (string, error) {
	s.calls = append(s.calls, "get "+id)
	if value, ok := s.values[id]; ok {
		return value, nil
	}
	return "", auth.ErrKeyMissing
}

func (s *testKeyring) Set(id, key string) error {
	s.calls = append(s.calls, "set "+id)
	s.values[id] = key
	return nil
}

func (s *testKeyring) Delete(id string) error {
	s.calls = append(s.calls, "delete "+id)
	delete(s.values, id)
	return nil
}

type testOpenAI struct {
	provider.Fake
	validation error
}

func (p *testOpenAI) Validate(context.Context) error { return p.validation }

func TestOpenAIProfileLifecycle(t *testing.T) {
	store := auth.Profiles{Dir: t.TempDir()}
	keys := &testKeyring{values: map[string]string{}}
	session := &testOpenAI{}
	testSecret := "synthetic-test-key"
	var opened string
	var usedKey string
	d := dependencies{
		profiles: func() (auth.Profiles, error) { return store, nil },
		keys:     keys,
		terminal: func(any) bool { return true },
		readSecret: func(context.Context, string, io.Reader, io.Writer) (string, error) {
			return testSecret, nil
		},
		openai: func(key, model string) openAISession {
			if model != "test-model" {
				t.Fatalf("unexpected model %q", model)
			}
			usedKey = key
			return session
		},
		runTUI: func(_ context.Context, p provider.Streamer, identity string, report bool, _ io.Reader, _ io.Writer) error {
			if p != session || !report {
				t.Fatal("expected the selected OpenAI profile, not a fallback")
			}
			opened = identity
			return nil
		},
	}
	run := func(args ...string) (string, error) {
		t.Helper()
		var output bytes.Buffer
		cmd := commands(d)
		cmd.SetOut(&output)
		cmd.SetErr(&output)
		cmd.SetArgs(args)
		err := cmd.ExecuteContext(t.Context())
		if strings.Contains(output.String(), "synthetic-") || (err != nil && strings.Contains(err.Error(), "synthetic-")) {
			t.Fatal("CLI exposed a secret")
		}
		return output.String(), err
	}
	ok := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	ok("profiles", "add", "work", "--model", "test-model")
	profile, err := store.Get("work")
	if err != nil {
		t.Fatal(err)
	}
	if list := ok("profiles", "list"); !strings.Contains(list, "work\topenai\tapi-key\ttest-model") {
		t.Fatalf("unexpected profiles: %q", list)
	}
	ok("login", "--profile", "work")
	session.validation = errors.New("rechazada")
	testSecret = "synthetic-rotation"
	if _, err := run("login", "--profile", "work"); !errors.Is(err, session.validation) {
		t.Fatalf("rotation returned %v", err)
	}
	ok("--profile", "work")
	if usedKey != "synthetic-test-key" || !strings.Contains(opened, "OpenAI · API key · work · test-model") {
		t.Fatal("failed rotation changed the active credential or profile")
	}
	ok("logout", "--profile", "work")
	if _, err := run("--profile", "work"); !errors.Is(err, auth.ErrKeyMissing) {
		t.Fatalf("after logout: %v", err)
	}
	session.validation = nil
	ok("--profile", "work", "--ephemeral")
	if !strings.Contains(opened, "Efímera") || usedKey != "synthetic-rotation" {
		t.Fatal("expected the ephemeral credential")
	}
	ref := profile.CredentialRef
	if want := []string{"set " + ref, "get " + ref, "delete " + ref, "get " + ref}; !reflect.DeepEqual(keys.calls, want) {
		t.Fatalf("keyring calls %v, want %v", keys.calls, want)
	}
}
