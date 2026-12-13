package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

type arguments map[string]string

func parse(raw json.RawMessage, keys []string) (arguments, error) {
	if !json.Valid(raw) {
		return nil, errors.New("argumentos inválidos")
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errors.New("argumentos inválidos")
	}
	values := make(arguments)
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, ok := keyToken.(string)
		if err != nil || !ok {
			return nil, errors.New("argumento inválido")
		}
		if _, exists := values[key]; exists {
			return nil, errors.New("argumento duplicado")
		}
		var value *string
		if err := decoder.Decode(&value); err != nil || value == nil {
			return nil, errors.New("argumento debe ser texto")
		}
		values[key] = *value
	}
	if len(values) != len(keys) {
		return nil, errors.New("argumentos inválidos")
	}
	for _, key := range keys {
		if _, ok := values[key]; !ok {
			return nil, errors.New("argumento requerido ausente")
		}
	}
	if path, ok := values["path"]; ok {
		if err := localPath(path); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func spec(name, description string, keys []string) agent.ToolSpec {
	properties := make(map[string]any, len(keys))
	for _, key := range keys {
		properties[key] = map[string]any{"type": "string"}
	}
	return agent.ToolSpec{Name: name, Description: description, Parameters: map[string]any{
		"type": "object", "properties": properties, "required": keys, "additionalProperties": false,
	}}
}

func readTool(name, description string, keys []string, run func(context.Context, arguments) (string, error)) agent.RegisteredTool {
	return agent.RegisteredTool{
		Spec: spec(name, description, keys),
		Validate: func(raw json.RawMessage) error {
			_, err := parse(raw, keys)
			return err
		},
		Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			args, err := parse(raw, keys)
			if err != nil {
				return "", err
			}
			return run(ctx, args)
		},
	}
}

func changeTool(name, description string, keys []string, prepare func(context.Context, arguments) (agent.PreparedTool, error)) agent.RegisteredTool {
	return agent.RegisteredTool{
		Spec: spec(name, description, keys),
		Validate: func(raw json.RawMessage) error {
			_, err := parse(raw, keys)
			return err
		},
		Prepare: func(ctx context.Context, raw json.RawMessage) (agent.PreparedTool, error) {
			args, err := parse(raw, keys)
			if err != nil {
				return agent.PreparedTool{}, err
			}
			return prepare(ctx, args)
		},
	}
}

func (w *Workspace) Registry(shell bool) []agent.RegisteredTool {
	result := []agent.RegisteredTool{
		readTool("read_file", "Lee un archivo UTF-8 del workspace, ruta relativa con /.", []string{"path"}, func(ctx context.Context, a arguments) (string, error) {
			return w.Read(ctx, a["path"])
		}),
		readTool("list_files", "Lista un directorio del workspace; usa . para la raíz.", []string{"path"}, func(ctx context.Context, a arguments) (string, error) {
			return w.List(ctx, a["path"])
		}),
		readTool("search_files", "Busca texto literal en archivos de un directorio del workspace.", []string{"path", "query"}, func(ctx context.Context, a arguments) (string, error) {
			return w.Search(ctx, a["path"], a["query"])
		}),
		changeTool("write_file", "Crea o reemplaza un archivo UTF-8; requiere aprobación del diff.", []string{"path", "content"}, func(ctx context.Context, a arguments) (agent.PreparedTool, error) {
			return w.PrepareChange(ctx, a["path"], a["content"], nil)
		}),
		changeTool("edit_file", "Reemplaza una coincidencia exacta y única; requiere aprobación del diff.", []string{"path", "old", "new"}, func(ctx context.Context, a arguments) (agent.PreparedTool, error) {
			old := a["old"]
			return w.PrepareChange(ctx, a["path"], a["new"], &old)
		}),
	}
	if shell {
		keys := []string{"program", "args_json"}
		result = append(result, changeTool("run_command", "Ejecuta un programa local con argumentos como array JSON de strings; requiere aprobación. Sin sandbox.", keys, func(ctx context.Context, a arguments) (agent.PreparedTool, error) {
			var argv []string
			if err := json.Unmarshal([]byte(a["args_json"]), &argv); err != nil || argv == nil || len(argv) > 64 || strings.ContainsRune(a["program"], 0) {
				return agent.PreparedTool{}, errors.New("argumentos del comando inválidos")
			}
			return w.PrepareCommand(ctx, a["program"], argv)
		}))
	}
	return result
}
