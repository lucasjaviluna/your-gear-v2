package auth

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentProfileCreationDoesNotReplaceExistingModel(t *testing.T) {
	store := Profiles{Dir: t.TempDir()}
	models := []string{"first-model", "second-model"}
	var results [2]error
	var group sync.WaitGroup
	for index, model := range models {
		group.Go(func() {
			_, results[index] = store.AddOpenAI(t.Context(), "work", model)
		})
	}
	group.Wait()
	p, err := store.Get("work")
	if err != nil {
		t.Fatal(err)
	}
	index := slices.Index(models, p.Model)
	if index < 0 || results[index] != nil || results[1-index] == nil ||
		!strings.Contains(results[1-index].Error(), "ya existe") {
		t.Fatalf("profile=%+v, errors=%v", p, results)
	}
	if _, err := store.Get("../work"); err == nil {
		t.Fatal("profile lookup allowed traversal")
	}
}

func TestNativeProfiles(t *testing.T) {
	store := Profiles{Dir: t.TempDir()}
	anthropic, err := store.AddAnthropic(t.Context(), "claude", "claude-test")
	if err != nil || anthropic.Provider != AnthropicProvider || anthropic.Mode != APIKeyMode {
		t.Fatalf("Anthropic profile: %+v %v", anthropic, err)
	}
	ollama, err := store.AddOllama(t.Context(), "local", "namespace/model:tag")
	if err != nil || ollama.Provider != OllamaProvider || ollama.Mode != LocalMode || ollama.CredentialRef == anthropic.CredentialRef {
		t.Fatalf("Ollama profile: %+v %v", ollama, err)
	}
	if actual, err := store.Get("local"); err != nil || actual != ollama {
		t.Fatalf("persisted local profile: %+v %v", actual, err)
	}
	if _, err := store.AddOllama(t.Context(), "invalid", "../model"); err == nil {
		t.Fatal("invalid model identifier accepted")
	}
}

func TestH5BProfiles(t *testing.T) {
	store := Profiles{Dir: t.TempDir()}
	gemini, err := store.AddGemini(t.Context(), "google", "gemini-test")
	if err != nil || gemini.Provider != GeminiProvider || gemini.Mode != APIKeyMode {
		t.Fatalf("Gemini: %+v %v", gemini, err)
	}
	router, err := store.AddOpenRouter(t.Context(), "router", "vendor/model")
	if err != nil || router.Provider != OpenRouterProvider || router.Mode != APIKeyMode || router.CredentialRef == gemini.CredentialRef {
		t.Fatalf("OpenRouter: %+v %v", router, err)
	}
	if actual, err := store.Get("router"); err != nil || actual != router {
		t.Fatalf("persisted profile: %+v %v", actual, err)
	}
	for _, model := range []string{"../model", "openrouter/auto", "model", "vendor/model/extra"} {
		if _, err := store.AddOpenRouter(t.Context(), "invalid", model); err == nil {
			t.Fatalf("accepted invalid model %q", model)
		}
	}
}
