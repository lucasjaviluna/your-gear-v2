package memory

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type MemoryConnector interface {
	Health(context.Context) error
	Retrieve(context.Context, string) ([]Entry, error)
	Save(context.Context, Note) (string, error)
}

type Entry struct {
	ID, Type, Title, Content string
}

type Note struct {
	Type, Title, Content, Session string
}

type YTK struct{ Config }

var unavailable = errors.New("YTK no disponible · revisá /memory doctor")
var protocol = errors.New("respuesta YTK incompatible")

func (y YTK) command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if !filepath.IsAbs(y.Binary) {
		return nil, errIntegrity
	}
	hash, err := fileHash(y.Binary)
	if err != nil || hash != y.Hash {
		return nil, errors.New("ejecutable YTK ausente o modificado · revisá /memory on")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(y.Database))
	if err != nil || parent != filepath.Dir(y.Database) {
		return nil, errors.New("directorio YTK inválido o redirigido")
	}
	cmd := exec.CommandContext(ctx, y.Binary, args...)
	cmd.Dir = filepath.Dir(y.Binary)
	cmd.WaitDelay = time.Second
	cmd.Env = []string{}
	for _, key := range []string{"SYSTEMROOT", "WINDIR", "TMP", "TEMP", "TMPDIR", "LANG"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	return cmd, nil
}

func (y YTK) args(op string) []string {
	return []string{op, "--project", y.Project, "--database", y.Database, "--area", y.Area}
}

type output struct{ buf bytes.Buffer }

func (o *output) Write(p []byte) (int, error) {
	if o.buf.Len()+len(p) > 16384 {
		return 0, protocol
	}
	return o.buf.Write(p)
}

func (y YTK) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd, err := y.command(ctx, args...)
	if err != nil {
		return nil, err
	}
	var out output
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return nil, unavailable
	}
	return out.buf.Bytes(), nil
}

func (y YTK) version(ctx context.Context) error {
	data, err := y.run(ctx, "--version")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(data)) != Version {
		return errors.New("se requiere YTK " + Version + " · usá /memory install")
	}
	return nil
}

func (y YTK) storage(ctx context.Context, op, status string, flags ...string) error {
	args := append(y.args(op), "--json")
	data, err := y.run(ctx, append(args, flags...)...)
	if err != nil {
		return err
	}
	var r struct {
		Schema                                       int
		Operation, Status, Database, ProjectID, Area string
	}
	if json.Unmarshal(data, &r) != nil || r.Schema != 1 || r.Operation != op || r.Status != status ||
		r.ProjectID != y.Project || r.Database != y.Database || r.Area != y.Area {
		return protocol
	}
	return nil
}

func (y YTK) Health(ctx context.Context) error {
	if err := y.version(ctx); err != nil {
		return err
	}
	if err := y.storage(ctx, "storage-doctor", "ready"); err != nil {
		return errors.New("base YTK ausente o incompatible · revisá el almacenamiento sin migrarlo")
	}
	return nil
}

// A short-lived stdio client only exposes YTK operations. The same process
// must own start, save and finish. Never replay a write after a lost response.
type client struct {
	input *json.Encoder
	lines *bufio.Scanner
	id    int
}

type object = map[string]any

func (c *client) request(method string, params object, result any) error {
	msg := object{"jsonrpc": "2.0", "method": method, "params": params}
	if result != nil {
		c.id++
		msg["id"] = c.id
	}
	if c.input.Encode(msg) != nil {
		return unavailable
	}
	if result == nil {
		return nil
	}
	for range 8 {
		if !c.lines.Scan() {
			return unavailable
		}
		var r struct {
			JSONRPC string
			ID      *int
			Method  string
			Result  json.RawMessage
			Error   json.RawMessage
		}
		if json.Unmarshal(c.lines.Bytes(), &r) != nil || r.JSONRPC != "2.0" {
			return protocol
		}
		if r.ID == nil && strings.HasPrefix(r.Method, "notifications/") {
			continue
		}
		if r.ID == nil || *r.ID != c.id || len(r.Error) > 0 || json.Unmarshal(r.Result, result) != nil {
			return protocol
		}
		return nil
	}
	return protocol
}

func (c *client) call(name string, args object, out any) error {
	var r struct {
		IsError           bool
		StructuredContent json.RawMessage
		Content           []struct{ Text string }
	}
	if err := c.request("tools/call", object{"name": name, "arguments": args}, &r); err != nil {
		return err
	}
	data := r.StructuredContent
	if len(data) == 0 && len(r.Content) == 1 {
		data = []byte(r.Content[0].Text)
	}
	if r.IsError || json.Unmarshal(data, out) != nil {
		return protocol
	}
	return nil
}

func (y YTK) withClient(parent context.Context, fn func(*client) error) error {
	if !y.Enabled {
		return unavailable
	}
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	cmd, err := y.command(ctx, append(y.args("mcp"), "--standalone")...)
	if err != nil {
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return unavailable
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return unavailable
	}
	defer out.Close()
	if cmd.Start() != nil {
		return unavailable
	}
	defer func() {
		in.Close()
		// Allow the service to release SQLite normally on EOF.
		timer := time.AfterFunc(500*time.Millisecond, cancel)
		cmd.Wait()
		timer.Stop()
	}()
	c := &client{input: json.NewEncoder(in), lines: bufio.NewScanner(out)}
	c.lines.Buffer(nil, 256<<10)
	const version = "2025-06-18"
	var hello struct {
		ProtocolVersion string
		ServerInfo      struct{ Name string }
	}
	params := object{"protocolVersion": version, "capabilities": object{}, "clientInfo": object{"name": "your-gear", "version": "2"}}
	if err := c.request("initialize", params, &hello); err != nil {
		return err
	}
	if hello.ProtocolVersion != version || hello.ServerInfo.Name != "ytk-memory" {
		return protocol
	}
	if err := c.request("notifications/initialized", object{}, nil); err != nil {
		return err
	}
	return fn(c)
}

func (y YTK) Retrieve(ctx context.Context, query string) ([]Entry, error) {
	keywords := terms(query)
	if len(keywords) == 0 {
		return nil, nil
	}
	var entries []Entry
	err := y.withClient(ctx, func(c *client) error {
		for _, term := range keywords {
			var r struct {
				Entries []struct {
					Entry
					ProjectID, Area, Status string
				}
			}
			if err := c.call("memory_search", object{"query": term, "limit": 3, "maxChars": 600}, &r); err != nil {
				return err
			}
			for _, item := range r.Entries {
				if item.ProjectID != y.Project || (y.Area != "" && item.Area != y.Area) || item.Status != "active" || item.ID == "" {
					return protocol
				}
				if !sensitive(item.Title+" "+item.Content) && !containsEntry(entries, item.ID) {
					entries = append(entries, item.Entry)
				}
				if len(entries) == 3 {
					return nil
				}
			}
		}
		return nil
	})
	return entries, err
}

func (y YTK) Save(ctx context.Context, note Note) (string, error) {
	if err := note.Validate(); err != nil {
		return "", err
	}
	var started struct{ SessionID string }
	err := y.withClient(ctx, func(c *client) error {
		if err := c.call("memory_session_start", object{"limit": 1, "maxChars": 100}, &started); err != nil {
			return err
		}
		if started.SessionID == "" || len(started.SessionID) > 100 {
			return protocol
		}
		args := object{
			"type":      note.Type,
			"title":     note.Title,
			"content":   note.Content,
			"sessionId": started.SessionID,
			"source":    "your-gear-v2",
			"tags":      []string{"gear-session:" + note.Session},
		}
		var saved struct {
			Stored  bool
			EntryID string
		}
		writeErr := c.call("memory_save", args, &saved)
		var finished struct{ SessionID string }
		finishErr := c.call("memory_session_finish", object{"sessionId": started.SessionID}, &finished)
		if writeErr != nil || !saved.Stored || saved.EntryID == "" {
			return errors.New("guardado sin confirmar · buscá la nota antes de reintentar")
		}
		if finishErr != nil || finished.SessionID != started.SessionID {
			return errors.New("nota guardada · cierre de sesión YTK sin confirmar")
		}
		return nil
	})
	return started.SessionID, err
}
