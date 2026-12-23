package provider

import "testing"

func TestMetricIdentityUsesConfiguredModel(t *testing.T) {
	for name, s := range map[string]Streamer{
		"openai": NewOpenAI("secret", "selected"), "chatgpt": &ChatGPT{Model: "selected"},
		"gemini": NewGemini("secret", "selected"), "openrouter": NewOpenRouter("secret", "selected"),
		"anthropic": NewAnthropic("secret", "selected"), "ollama": NewOllama("selected"),
	} {
		if got, m := ModelIdentity(s); got != name || m != "selected" {
			t.Fatalf("unexpected metadata for %s", name)
		}
	}
}
