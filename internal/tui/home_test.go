package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

func TestHomePlanSelectionAndCancelledOpen(t *testing.T) {
	profile := auth.Profile{ID: "personal", Mode: auth.ChatGPTMode}
	m := &home{ctx: t.Context(), width: 80, height: 24, actions: HomeActions{
		List: func() ([]auth.Profile, error) { return []auth.Profile{profile}, nil },
		Models: func(_ context.Context, p auth.Profile) ([]string, error) {
			if p != profile {
				t.Fatal("catalog requested for a different profile")
			}
			return []string{"first", "chosen"}, nil
		},
		Open: func(ctx context.Context, p auth.Profile) (provider.Streamer, string, error) {
			if p.ID != profile.ID || p.Mode != profile.Mode || p.Model != "chosen" {
				t.Fatalf("unexpected selection: %+v", p)
			}
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			return provider.Fake{}, "ChatGPT · Plan · chosen", nil
		},
	}}
	m.Update(m.Init()())
	for range 3 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, catalog := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(catalog())
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, open := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	result := open()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(result)
	if m.chat != nil {
		t.Fatal("a late result opened the chat after cancellation")
	}
	_, open = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(open())
	if m.chat == nil || !strings.Contains(m.View().Content, "ChatGPT · Plan · chosen") {
		t.Fatal("retry did not open the selected model")
	}
	m.Update(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	if m.chat != nil {
		t.Fatal("returning to profiles retained the chat")
	}
}

func TestHomeAPIKeyRecoveryAndEphemeralChat(t *testing.T) {
	const key = "synthetic-secret"
	m := &home{ctx: t.Context(), width: 80, height: 24, page: profileMenu, selected: 1,
		profile: auth.Profile{ID: "trabajo", Mode: auth.APIKeyMode}, actions: HomeActions{
			Connect: func(_ context.Context, p auth.Profile, received string, ephemeral, consent bool, _ func(string) error) (provider.Streamer, string, error) {
				if p.ID != "trabajo" || received != key || consent {
					t.Fatal("unexpected credential operation")
				}
				if !ephemeral {
					return nil, "", errors.New("almacén bloqueado")
				}
				return provider.Fake{}, "API key · Efímera", nil
			},
		}}
	for attempt := range 2 {
		if attempt == 1 {
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m.field.SetValue(key)
		if strings.Contains(m.View().Content, key) {
			t.Fatal("API key was displayed")
		}
		_, submit := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.field.Value() != "" {
			t.Fatal("API key retained in the editor")
		}
		m.Update(submit())
		if attempt == 0 && (m.chat != nil || m.status != "almacén bloqueado") {
			t.Fatal("keyring error did not return to profile actions")
		}
	}
	if m.chat == nil || !strings.Contains(m.View().Content, "Efímera") {
		t.Fatal("ephemeral recovery did not open chat")
	}
}
