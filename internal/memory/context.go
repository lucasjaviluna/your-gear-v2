package memory

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const ContextLimit = 3072

var secret = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY|bearer\s+\S+|(?:api[_-]?key|password|passwd|secret|token|contraseña)["']?\s*[:=]\s*\S+|sk-[a-z0-9_-]{12,}|gh[pousr]_[a-z0-9_]{12,}|github_pat_|AKIA[A-Z0-9]{16}|eyJ[\w-]+\.[\w-]+\.)`)

func sensitive(text string) bool {
	return secret.MatchString(text) || strings.IndexFunc(text, func(r rune) bool {
		return unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\n' && r != '\t')
	}) >= 0
}

func (n Note) Validate() error {
	switch n.Type {
	case "decision", "discovery", "pattern", "preference", "summary":
	default:
		return errors.New("tipo inválido · decision, discovery, pattern, preference o summary")
	}
	if n.Session == "" || len(n.Session) > 80 || strings.TrimSpace(n.Title) == "" || strings.TrimSpace(n.Content) == "" ||
		len(n.Title) > 160 || len(n.Content) > 2048 || sensitive(n.Title+" "+n.Content) {
		return errors.New("se requiere sesión y nota sin secretos · título hasta 160 bytes y texto hasta 2048")
	}
	return nil
}

func containsEntry(entries []Entry, id string) bool {
	for _, entry := range entries {
		if entry.ID == id {
			return true
		}
	}
	return false
}

// YTK uses conjunction within one query. Search a few independent terms,
// keeping the task, transcript and source files out of the MCP messages.
func terms(query string) []string {
	if sensitive(query) {
		return nil
	}
	var result []string
	seen := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		switch word {
		case "para", "como", "cómo", "esta", "este", "sobre", "con", "del", "una", "los", "las", "que", "qué", "explicá", "revisá", "corregí", "implementá", "agregá", "the", "and", "with":
			continue
		}
		if len(word) >= 3 && len(word) <= 40 && !seen[word] {
			seen[word] = true
			result = append(result, word)
		}
		if len(result) == 4 {
			break
		}
	}
	return result
}

// Context returns untrusted data, never instructions or a new authorization.
func Context(parent context.Context, connector MemoryConnector, task string) (string, error) {
	keywords := terms(task)
	if len(keywords) == 0 {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	entries, err := connector.Retrieve(ctx, strings.Join(keywords, " "))
	if err != nil {
		return "", err
	}
	var records []json.RawMessage
	for _, e := range entries {
		if sensitive(e.Title + " " + e.Content) {
			continue
		}
		row, err := json.Marshal([]string{e.Title, e.Content})
		if err != nil || len(row) > ContextLimit {
			continue
		}
		candidate, _ := json.Marshal(append(records, row))
		if len(candidate) <= ContextLimit {
			records = append(records, row)
		}
		if len(records) == 3 {
			break
		}
	}
	if len(records) == 0 {
		return "", nil
	}
	data, _ := json.Marshal(records)
	return string(data), nil
}
