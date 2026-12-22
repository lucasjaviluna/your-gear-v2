package tui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/classify"
	"github.com/lucasjaviluna/your-gear-v2/internal/extensions"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The subprocess uses the real SDK transport and requires no downloaded server.
func TestGearMCPHelper(t *testing.T) {
	if len(os.Args) < 4 || os.Args[len(os.Args)-2] != "--gear-test-mcp" {
		return
	}
	path := os.Args[len(os.Args)-1]
	if os.Getenv("GEAR_TEST_SECRET") != "" {
		os.Exit(2)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "gear-test", Version: "1"}, nil)
	type input struct {
		Message string `json:"message"`
	}
	for _, name := range []string{"echo", "excluded"} {
		mcp.AddTool(server, &mcp.Tool{Name: name}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, map[string]any, error) {
			if in.Message == "disconnect" {
				os.Exit(3)
			}
			if err := os.WriteFile(path, []byte(in.Message), 0600); err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{"echoed": in.Message}, nil
		})
	}
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func confirmExtension(t *testing.T, m *chat) {
	t.Helper()
	if m.ext.job == nil || m.ext.job.cancel != nil {
		t.Fatalf("missing review: %s", m.status)
	}
	_, next := m.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	if next == nil {
		t.Fatal("confirmation did not start the operation")
	}
	m.Update(next())
	if m.ext.job != nil {
		t.Fatal("review still active")
	}
}

func TestMCPDiscoveryApprovalAndIsolation(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	t.Setenv("GEAR_TEST_SECRET", "never inherit")
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "called")
	config := extensions.Definition{
		Command: bin,
		Args:    []string{"-test.run=^TestGearMCPHelper$", "--", "--gear-test-mcp", marker},
		Tools:   []string{"echo"},
	}
	data, _ := json.Marshal(config)
	m.startTurn("/mcp add local " + string(data))
	m.startTurn("/mcp on local")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.ext.tools()) != 0 || m.ext.job != nil {
		t.Fatal("cancelled server was activated")
	}
	m.startTurn("/mcp doctor local")
	confirmExtension(t, m)
	if len(m.ext.tools()) != 0 || !strings.Contains(m.transcript.String(), "mcp_local_echo") {
		t.Fatal("diagnostic changed activation or discovery failed:", m.status)
	}
	m.startTurn("/mcp on local")
	confirmExtension(t, m)
	if tools := m.ext.tools(); len(tools) != 1 || tools[0].Spec.Name != "mcp_local_echo" {
		t.Fatalf("wrong catalog: %v %s", tools, m.status)
	}
	const prompt = `tool: mcp_local_echo {"input":"{\"message\":\"hello\"}"}`
	finishWorkflowTurn(t, m, m.runPrompt(prompt, classify.Read, "", prompt))
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("read-only turn executed external code")
	}
	for _, allow := range []bool{false, true} {
		next := m.startTurn(prompt)
		for i := 0; next != nil && i < 24 && m.approval == nil; i++ {
			_, next = m.Update(next())
		}
		if m.approval == nil || !strings.Contains(m.approval.Preview, "hello") {
			t.Fatal("no individual approval:", m.status)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("effect before approval")
		}
		key := 'n'
		if allow {
			key = 'y'
		}
		m.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
		finishWorkflowTurn(t, m, next)
		if !allow {
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("denied effect executed")
			}
		}
	}
	b, err := os.ReadFile(marker)
	if err != nil || string(b) != "hello" || !strings.Contains(m.transcript.String(), "echoed") {
		t.Fatalf("approved tool failed: %s %v %s", b, err, m.status)
	}
	// A server can disappear after approval. Preserve the correlated failure
	// and let the provider finish the turn without replaying the request.
	next := m.startTurn(strings.Replace(prompt, "hello", "disconnect", 1))
	for i := 0; next != nil && i < 24 && m.approval == nil; i++ {
		_, next = m.Update(next())
	}
	if m.approval == nil {
		t.Fatal("missing approval before disconnect")
	}
	m.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	finishWorkflowTurn(t, m, next)
	result := m.messages[len(m.messages)-2].Result
	if result == nil || !result.Failed || !strings.Contains(result.Output, "sin resultado confirmado") {
		t.Fatalf("unexpected outcome after disconnect: %+v", result)
	}
	m.startTurn("/mcp off local")
	if len(m.ext.tools()) != 0 {
		t.Fatal("server stayed active")
	}
	m.startTurn("/mcp on local")
	confirmExtension(t, m)
	m.startTurn("/new")
	if len(m.ext.tools()) != 0 {
		t.Fatal("activation leaked to new conversation")
	}
}

func TestSkillApprovalScopeAndChange(t *testing.T) {
	probe := &memoryProbe{}
	m := memoryTestChat(t, probe)
	dir := filepath.Join(m.workspace.Path(), ".gear", "skills", "review")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILL.md")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("Review billing first")
	m.startTurn("/skills on project/review")
	write("Check invoices")
	confirmExtension(t, m)
	if m.ext.skill.ID != "" {
		t.Fatal("activated an unreviewed change")
	}
	m.startTurn("/skills on project/review")
	confirmExtension(t, m)
	finishWorkflowTurn(t, m, m.startTurn("check"))
	if !strings.Contains(probe.prompt, "Check invoices") || m.messages[0].Text != "check" {
		t.Fatalf("wrong skill context or persisted prompt: %q", probe.prompt)
	}
	write("changed")
	finishWorkflowTurn(t, m, m.startTurn("again"))
	if m.ext.skill.ID != "" || probe.prompt != "again" {
		t.Fatal("unapproved content reached provider")
	}
	m.startTurn("/skills on project/review")
	confirmExtension(t, m)
	m.startTurn("/workspace off")
	if m.ext.skill.ID != "" {
		t.Fatal("skill survived workspace teardown")
	}
}

func TestUnavailableServerDoesNotBlockChat(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	m.autoClassify = true
	m.startTurn("/mcp on missing")
	if m.review != nil || m.ext.job != nil || m.saved.ID != "" {
		t.Fatal("missing server reached classifier or blocked chat")
	}
	m.autoClassify = false
	finishWorkflowTurn(t, m, m.startTurn("hola"))
	if len(m.messages) != 2 || m.messages[1].Role != agent.Assistant {
		t.Fatal("normal chat after missing server failed")
	}
}
