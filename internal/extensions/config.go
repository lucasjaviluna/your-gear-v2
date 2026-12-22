// Package extensions owns user-approved server definitions and skill snapshots.
// A workspace can publish Markdown, never executable server configuration.
package extensions

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var alias = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)
var toolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,42}$`)
var skillName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Catalog struct {
	User, Workspace string
}

func Local(workspace string) (Catalog, error) {
	dir, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(dir) || !filepath.IsAbs(workspace) {
		return Catalog{}, errors.New("configuración o workspace no disponible")
	}
	user := filepath.Join(dir, "your-gear")
	if inside(workspace, user) || inside(user, workspace) {
		return Catalog{}, errors.New("seleccioná un proyecto separado de la configuración de Gear")
	}
	return Catalog{User: user, Workspace: workspace}, nil
}

func inside(dir, file string) bool {
	rel, err := filepath.Rel(dir, file)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func readable(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool {
		return unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\n' && r != '\t')
	}) == -1
}

func readLocal(root, name string, limit int64) ([]byte, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	path := ""
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		path = filepath.Join(path, part)
		info, err := r.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || (path == name && !info.Mode().IsRegular()) {
			return nil, errors.New("archivo local ausente o redirigido")
		}
	}
	f, err := r.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("tamaño de archivo inválido")
	}
	return data, nil
}

type Definition struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Tools   []string `json:"tools,omitempty"`
}

type Server struct {
	Definition
	Name, Workspace, Hash string
}

func (c Catalog) ServerDir() string { return filepath.Join(c.User, "mcp") }

func (c Catalog) Servers() ([]string, error) {
	items, err := os.ReadDir(c.ServerDir())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range items {
		name, ok := strings.CutSuffix(item.Name(), ".json")
		if ok && alias.MatchString(name) && item.Type().IsRegular() {
			names = append(names, name)
		}
	}
	return names, nil
}

func parseDefinition(data []byte) (Definition, error) {
	var d Definition
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > 8192 || !json.Valid(data) || dec.Decode(&d) != nil || !filepath.IsAbs(d.Command) || len(d.Args) > 32 || len(d.Tools) > 16 {
		return d, errors.New("se requiere JSON con command absoluto, args y tools opcionales")
	}
	for _, arg := range append([]string{d.Command}, d.Args...) {
		if !readable(arg) || strings.ContainsAny(arg, "\t\n") {
			return d, errors.New("argumento MCP inválido")
		}
	}
	for _, name := range d.Tools {
		if !toolName.MatchString(name) {
			return d, errors.New("nombre de herramienta MCP inválido")
		}
	}
	return d, nil
}

// Add only creates a user-owned definition. It cannot replace a prior command.
func (c Catalog) Add(name, data string) error {
	if !alias.MatchString(name) || !filepath.IsLocal(name+".json") {
		return errors.New("alias MCP inválido")
	}
	d, err := parseDefinition([]byte(data))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.ServerDir(), 0700); err != nil {
		return err
	}
	path := filepath.Join(c.ServerDir(), name+".json")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("no se pudo crear la configuración · revisá si ya existe")
	}
	if err := errors.Join(json.NewEncoder(f).Encode(d), f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func binaryHash(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 256<<20 {
		return "", errors.New("ejecutable MCP inválido o demasiado grande")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, info.Size()+1)); err != nil || n != info.Size() {
		return "", errors.New("el ejecutable cambió durante la lectura")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (c Catalog) Server(name string) (Server, error) {
	if !alias.MatchString(name) || !filepath.IsLocal(name+".json") {
		return Server{}, errors.New("alias inválido")
	}
	data, err := readLocal(c.User, filepath.Join("mcp", name+".json"), 8192)
	if err != nil {
		return Server{}, errors.New("servidor no configurado · /mcp list")
	}
	d, err := parseDefinition(data)
	if err != nil {
		return Server{}, err
	}
	path, err := filepath.EvalSymlinks(d.Command)
	if err != nil || inside(c.Workspace, path) {
		return Server{}, errors.New("elegí un ejecutable confiable fuera del workspace")
	}
	d.Command = path
	hash, err := binaryHash(path)
	if err != nil {
		return Server{}, err
	}
	return Server{Definition: d, Name: name, Workspace: c.Workspace, Hash: hash}, nil
}

type Skill struct {
	ID, Path, Hash, Content string
}

func (c Catalog) Skills() ([]string, error) {
	var names []string
	for scope, root := range map[string]string{"user": c.User, "project": filepath.Join(c.Workspace, ".gear")} {
		dir := filepath.Join(root, "skills")
		if scope == "project" {
			info, err := os.Lstat(root)
			if err != nil || !info.IsDir() {
				continue
			}
		}
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.IsDir() {
			return nil, errors.New("directorio de skills inválido")
		}
		items, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			id := scope + "/" + item.Name()
			if item.IsDir() && skillName.MatchString(item.Name()) {
				names = append(names, id)
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

func (c Catalog) Skill(id string) (Skill, error) {
	scope, name, _ := strings.Cut(id, "/")
	if !skillName.MatchString(name) || !filepath.IsLocal(name) || (scope != "user" && scope != "project") {
		return Skill{}, errors.New("usá user/NOMBRE o project/NOMBRE")
	}
	root, path := c.User, filepath.Join("skills", name, "SKILL.md")
	if scope == "project" {
		root, path = c.Workspace, filepath.Join(".gear", path)
	}
	b, err := readLocal(root, path, 4096)
	body := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	if err != nil || body == "" || !readable(body) {
		return Skill{}, errors.New("SKILL.md debe ser local, UTF-8 y de hasta 4096 bytes")
	}
	return Skill{ID: id, Path: filepath.Join(root, path), Hash: fmt.Sprintf("%x", sha256.Sum256(b)), Content: body}, nil
}
