package provider

// ModelIdentity deliberately excludes profile, account, transport and credentials.
// The configured model name is local input and must be pseudonymized for logs.
func ModelIdentity(s Streamer) (string, string) {
	switch p := s.(type) {
	case *OpenAI:
		return "openai", p.model
	case *ChatGPT:
		return "chatgpt", p.Model
	case *MessagesAPI:
		if p.ollama {
			return "ollama", p.model
		}
		return "anthropic", p.model
	case *ChatAPI:
		if p.router {
			return "openrouter", p.model
		}
		return "gemini", p.model
	case Fake, *Fake:
		return "simulator", "local"
	}
	return "unknown", ""
}
