package provider

// InputContextBudget is an estimate for the API route. Plan eligibility alone
// does not establish the effective window, so the plan adapter uses the fallback.
func (p *OpenAI) InputContextBudget() int {
	switch p.model {
	case "gpt-5.2", "gpt-5.2-2025-12-11":
		return 400000 - 4096 - 1024
	case "gpt-4.1", "gpt-4.1-2025-04-14":
		return 1047576 - 4096 - 1024
	default:
		return 0
	}
}
