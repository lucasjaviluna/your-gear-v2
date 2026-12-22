package extensions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerConfigurationAndBinding(t *testing.T) {
	c := Catalog{User: t.TempDir(), Workspace: t.TempDir()}
	if names, err := c.Servers(); err != nil || len(names) != 0 {
		t.Fatal("new installation:", names, err)
	}
	for _, bad := range []string{`{"command":"./server"}`, `{"command":"relative","env":{"API_KEY":"hidden"}}`, `{"command":""}`} {
		if c.Add("demo", bad) == nil {
			t.Fatalf("accepted invalid configuration: %s", bad)
		}
	}
	path := filepath.Join(c.User, "binary")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(Definition{Command: path, Tools: []string{"echo"}})
	if c.Add("../bad", string(data)) == nil {
		t.Fatal("escaped config directory")
	}
	if err := c.Add("demo", string(data)); err != nil {
		t.Fatal(err)
	}
	if c.Add("demo", string(data)) == nil {
		t.Fatal("overwrote an existing definition")
	}
	s, err := c.Server("demo")
	if err != nil || s.Hash == "" || s.Tools[0] != "echo" {
		t.Fatalf("bad snapshot: %+v %v", s, err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Discover(t.Context()); err == nil || !strings.Contains(err.Error(), "cambió") {
		t.Fatalf("did not detect changed binary: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Discover(ctx); err != context.Canceled {
		t.Fatal("cancelled discovery reached the executable")
	}
}

func TestToolArgumentsAndPreview(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name":  map[string]any{"type": "string"},
			"count": map[string]any{"type": "integer"},
		},
		"required":             []string{"name"},
		"additionalProperties": false,
	}
	e, err := describe(&mcp.Tool{Name: "echo", InputSchema: schema})
	if err != nil {
		t.Fatal(err)
	}
	s := Server{Name: "demo"}
	tool := s.register(e)
	if tool.Spec.Name != "mcp_demo_echo" || tool.Execute != nil || tool.Prepare == nil {
		t.Fatal("tool bypasses approval or has no namespace")
	}
	for _, raw := range []string{`{}`, `{"input":"null"}`, `{"input":"{}"}`, `{"input":"{\"name\":1}"}`, `{"input":"{\"name\":\"ok\"}","extra":"x"}`} {
		if tool.Validate([]byte(raw)) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	numeric, err := e.arguments([]byte(`{"input":"{\"name\":\"ok\",\"count\":9007199254740993}"}`))
	if err != nil || !strings.Contains(string(numeric), "9007199254740993") {
		t.Fatalf("numeric argument changed: %s %v", numeric, err)
	}
	raw := []byte(`{"input":"{\"name\":\"hola\"}"}`)
	prepared, err := tool.Prepare(t.Context(), raw)
	if err != nil || !strings.Contains(prepared.Preview, `{"name":"hola"}`) || prepared.Run == nil {
		t.Fatalf("invalid preview: %q %v", prepared.Preview, err)
	}
	for _, bad := range []*mcp.Tool{
		{Name: "bad name", InputSchema: schema},
		{Name: "nested", InputSchema: map[string]any{"type": "array"}},
		{Name: "remote", InputSchema: map[string]any{"type": "object", "$ref": "https://example.invalid/a"}},
	} {
		if _, err := describe(bad); err == nil {
			t.Errorf("unexpected tool %s", bad.Name)
		}
	}
}

func TestSkillBoundariesAndScopes(t *testing.T) {
	c := Catalog{User: t.TempDir(), Workspace: t.TempDir()}
	for _, root := range []string{c.User, filepath.Join(c.Workspace, ".gear")} {
		dir := filepath.Join(root, "skills", "review")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(filepath.Base(root)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	names, err := c.Skills()
	if err != nil || strings.Join(names, ",") != "project/review,user/review" {
		t.Fatalf("scoped identities: %v %v", names, err)
	}
	project, err := c.Skill("project/review")
	if err != nil || project.Content != ".gear" {
		t.Fatal(project, err)
	}
	user, err := c.Skill("user/review")
	if err != nil || user.Hash == project.Hash || user.Path == project.Path {
		t.Fatal("skill collision:", user, err)
	}
	for _, name := range []string{"../review", "user/../project", "project/.", "other/review"} {
		if _, err := c.Skill(name); err == nil {
			t.Fatal("accepted", name)
		}
	}
	for _, body := range []string{"\x1b[2J", "\u202eunsafe", strings.Repeat("x", 4097)} {
		if err := os.WriteFile(project.Path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Skill(project.ID); err == nil {
			t.Fatal("accepted unsafe or oversized skill")
		}
	}
	if err := os.Remove(project.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(user.Path, project.Path); err == nil {
		if _, err := c.Skill(project.ID); err == nil {
			t.Fatal("followed a symlink outside the project")
		}
	}
}
