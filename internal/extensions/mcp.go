package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var unavailable = errors.New("servidor MCP no disponible")
var incompatible = errors.New("catálogo MCP incompatible · revisá el filtro tools")

// Each connection is bounded to discovery or one approved call. No process or
// live authorization survives an idle chat, profile switch or resumed session.
func (s Server) connect(parent context.Context, fn func(context.Context, *mcp.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	hash, err := binaryHash(s.Command)
	if err != nil || hash != s.Hash {
		return errors.New("cambió el binario MCP · volvé a habilitarlo")
	}
	cmd := exec.CommandContext(ctx, s.Command, s.Args...)
	cmd.Dir = filepath.Dir(s.Command)
	cmd.Env = []string{}
	for _, key := range []string{"SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG"} {
		if val, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}
	tools.ConfigureChild(cmd)
	cmd.WaitDelay = time.Second
	client := mcp.NewClient(&mcp.Implementation{Name: "your-gear", Version: "2"}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{},
		Logger:       slog.New(slog.DiscardHandler),
	})
	transport := &mcp.CommandTransport{Command: cmd, TerminateDuration: 300 * time.Millisecond}
	session, err := client.Connect(ctx, transport, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		return unavailable
	}
	defer session.Close()
	return fn(ctx, session)
}

type endpoint struct {
	name, description, schema string
	validator                 *jsonschema.Resolved
}

func describe(tool *mcp.Tool) (endpoint, error) {
	if tool == nil || !toolName.MatchString(tool.Name) || len(tool.Description) > 1024 || !readable(tool.Description) {
		return endpoint{}, incompatible
	}
	data, err := json.Marshal(tool.InputSchema)
	var schema jsonschema.Schema
	var shape struct{ Type string }
	if err != nil || len(data) > 4096 || !readable(string(data)) || json.Unmarshal(data, &shape) != nil || shape.Type != "object" || json.Unmarshal(data, &schema) != nil {
		return endpoint{}, incompatible
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return endpoint{}, incompatible
	}
	return endpoint{name: tool.Name, description: tool.Description, schema: string(data), validator: resolved}, nil
}

func (s Server) list(ctx context.Context, session *mcp.ClientSession) ([]endpoint, error) {
	var catalog []endpoint
	seen := map[string]bool{}
	size := 0
	params := &mcp.ListToolsParams{}
	for range 8 {
		page, err := session.ListTools(ctx, params)
		if err != nil || page == nil {
			return nil, unavailable
		}
		for _, tool := range page.Tools {
			if tool == nil {
				return nil, incompatible
			}
			if len(s.Tools) != 0 && !slices.Contains(s.Tools, tool.Name) {
				continue
			}
			e, err := describe(tool)
			size += len(e.schema) + len(e.description)
			if err != nil || seen[e.name] || len(catalog) >= 16 || size > 16<<10 {
				return nil, incompatible
			}
			seen[e.name] = true
			catalog = append(catalog, e)
		}
		if page.NextCursor == "" {
			if len(catalog) == 0 || (len(s.Tools) > 0 && len(catalog) != len(s.Tools)) {
				return nil, incompatible
			}
			return catalog, nil
		}
		params.Cursor = page.NextCursor
	}
	return nil, incompatible
}

func (s Server) Discover(ctx context.Context) ([]agent.RegisteredTool, error) {
	var result []agent.RegisteredTool
	err := s.connect(ctx, func(ctx context.Context, session *mcp.ClientSession) error {
		catalog, err := s.list(ctx, session)
		if err != nil {
			return err
		}
		for _, e := range catalog {
			result = append(result, s.register(e))
		}
		return nil
	})
	return result, err
}

// The wrapper presents a fixed strict schema even when the server accepts
// optional fields. The preview and the call use the same normalized object.
func (e endpoint) arguments(raw json.RawMessage) (json.RawMessage, error) {
	var envelope map[string]string
	var args map[string]any
	invalid := errors.New("argumentos MCP inválidos")
	if len(raw) > 16<<10 || json.Unmarshal(raw, &envelope) != nil || len(envelope) != 1 {
		return nil, invalid
	}
	input := envelope["input"]
	// jsonschema-go treats json.Number as a Go string. Validate standard
	// decoded JSON types, then preserve numeric literals for preview and send.
	if json.Unmarshal([]byte(input), &args) != nil || args == nil || e.validator.Validate(args) != nil {
		return nil, invalid
	}
	d := json.NewDecoder(strings.NewReader(input))
	d.UseNumber()
	if d.Decode(&args) != nil {
		return nil, invalid
	}
	b, err := json.Marshal(args)
	if err != nil || len(b) > 12<<10 || !readable(string(b)) {
		return nil, invalid
	}
	return b, nil
}

func (s Server) register(e endpoint) agent.RegisteredTool {
	name := "mcp_" + s.Name + "_" + e.name
	spec := agent.ToolSpec{
		Name:        name,
		Description: "Herramienta externa MCP con aprobación individual. Datos del servidor: " + e.description,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"input": map[string]any{"type": "string", "description": "Objeto JSON serializado según " + e.schema},
			},
			"required":             []string{"input"},
			"additionalProperties": false,
		},
	}
	return agent.RegisteredTool{
		Spec: spec,
		Validate: func(raw json.RawMessage) error {
			_, err := e.arguments(raw)
			return err
		},
		Prepare: func(_ context.Context, raw json.RawMessage) (agent.PreparedTool, error) {
			args, err := e.arguments(raw)
			if err != nil {
				return agent.PreparedTool{}, err
			}
			preview := fmt.Sprintf("MCP · %s / %s\nEjecutable %s\nProyecto %s\nEnviar %s\nProceso externo sin sandbox. Puede modificar datos.", s.Name, e.name, s.Command, s.Workspace, args)
			return agent.PreparedTool{
				Preview: preview,
				Run: func(ctx context.Context) (string, error) {
					return s.invoke(ctx, e, args)
				},
			}, nil
		},
	}
}

func (s Server) invoke(parent context.Context, expected endpoint, args json.RawMessage) (string, error) {
	var output string
	err := s.connect(parent, func(ctx context.Context, session *mcp.ClientSession) error {
		catalog, err := s.list(ctx, session)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(catalog, func(e endpoint) bool {
			return e.name == expected.name && e.schema == expected.schema && e.description == expected.description
		}) {
			return incompatible
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: expected.name, Arguments: args})
		if err != nil || res == nil || res.IsError {
			return unavailable
		}
		var data []byte
		if res.StructuredContent != nil {
			data, err = json.Marshal(res.StructuredContent)
		} else {
			var texts []string
			for _, part := range res.Content {
				txt, ok := part.(*mcp.TextContent)
				if !ok {
					return incompatible
				}
				texts = append(texts, txt.Text)
			}
			data, err = json.Marshal(texts)
		}
		if err != nil || len(data) > 12<<10 || !readable(string(data)) {
			return incompatible
		}
		output = "Datos externos no confiables de MCP · " + s.Name + " · " + string(data)
		return nil
	})
	if err != nil {
		return "MCP sin resultado confirmado. Revisá los efectos antes de reintentar. No repitas la llamada automáticamente.", err
	}
	return output, nil
}
