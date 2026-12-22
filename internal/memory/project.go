// Package memory binds optional, curated project knowledge to a local profile.
// Only the YTK executable opens its own database.
package memory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

type Project struct {
	Root, Workspace, Scope string
}

type Config struct {
	Binary, Hash, Database, Project, Area string
	Enabled                               bool
}

type Proposal struct {
	Config
	Action string
}

func Local(workspace, scope string) (Project, error) {
	root, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(root) || !filepath.IsAbs(workspace) {
		return Project{}, errors.New("directorio local de memoria no disponible")
	}
	root = filepath.Join(root, "your-gear", "memory")
	if inside(workspace, root) || inside(root, workspace) {
		return Project{}, errors.New("elegí un proyecto que no incluya la configuración de Gear")
	}
	return Project{Root: root, Workspace: workspace, Scope: scope}, nil
}

func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func (p Project) settings() string {
	return filepath.Join(p.Root, "profiles", digest([]byte(p.Workspace+"\x00"+p.Scope))+".json")
}

func (p Project) Load() (Config, error) {
	var c Config
	b, err := os.ReadFile(p.settings())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil || json.Unmarshal(b, &c) != nil || !filepath.IsAbs(c.Binary) || !filepath.IsAbs(c.Database) || c.Project == "" || c.Hash == "" {
		return Config{}, errors.New("configuración YTK inválida")
	}
	return c, nil
}

func (p Project) persist(c Config) error {
	dir := filepath.Dir(p.settings())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(c), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), p.settings())
}

func (p Project) Disable() error {
	c, err := p.Load()
	if err != nil || !c.Enabled {
		return err
	}
	c.Enabled = false
	return p.persist(c)
}

func fileHash(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxBinary {
		return "", errIntegrity
	}
	f, err := os.Open(path)
	if err != nil {
		return "", errIntegrity
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, maxBinary+1)); err != nil || n != info.Size() {
		return "", errIntegrity
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (p Project) discover(c *Config) error {
	// A checkout cannot point Gear at arbitrary databases or executables.
	var local struct {
		Slug     string `json:"project_slug"`
		ID       string `json:"projectId"`
		Database string `json:"database"`
		Area     string `json:"default_area"`
	}
	path := filepath.Join(p.Workspace, ".ytk-memory.json")
	config, err := os.Lstat(path)
	if err == nil {
		if !config.Mode().IsRegular() || config.Size() > 16384 {
			return errors.New("revisá .ytk-memory.json")
		}
		b, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(b, &local) != nil {
			return errors.New("revisá .ytk-memory.json")
		}
		c.Project, c.Area = local.Slug, local.Area
		if c.Project == "" {
			c.Project = local.ID
		}
		c.Database = local.Database
		if c.Database == "" {
			c.Database = filepath.Join(".ytk-memory", "ytk-memory.sqlite")
		}
		if !filepath.IsAbs(c.Database) {
			c.Database = filepath.Join(p.Workspace, c.Database)
		}
		c.Database = filepath.Clean(c.Database)
		dir := filepath.Join(p.Workspace, ".ytk-memory")
		parent, err := filepath.EvalSymlinks(filepath.Dir(c.Database))
		if err != nil || parent != filepath.Dir(c.Database) || !inside(dir, parent) || c.Project == "" || sensitive(c.Project+" "+c.Area) {
			return errors.New("para reutilizar YTK se requiere proyecto y base existente en .ytk-memory")
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	key := digest([]byte(p.Workspace))
	c.Project = "gear-" + key[:24]
	c.Database = filepath.Join(p.Root, "projects", key, "ytk-memory.sqlite")
	return nil
}

// Preview never runs a candidate from PATH or creates storage.
func (p Project) Preview() (Proposal, error) {
	c, err := p.Load()
	if err != nil {
		return Proposal{}, err
	}
	existing := c.Database != ""
	if !existing {
		if err := p.discover(&c); err != nil {
			return Proposal{}, err
		}
	}
	path := p.Managed()
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		path = c.Binary
		if path == "" {
			path, err = exec.LookPath("ytk-memory")
			if err != nil || !filepath.IsAbs(path) {
				return Proposal{}, errors.New("YTK no encontrado · usá /memory install")
			}
		}
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil || inside(p.Workspace, path) {
		return Proposal{}, errors.New("se requiere un ejecutable confiable fuera del workspace")
	}
	hash, err := fileHash(path)
	if err != nil {
		return Proposal{}, err
	}
	c.Binary, c.Hash, c.Enabled = path, hash, false
	action := "reuse"
	info, err := os.Lstat(c.Database)
	if os.IsNotExist(err) && !existing && !inside(p.Workspace, c.Database) {
		action = "create"
	} else if err != nil || !info.Mode().IsRegular() {
		return Proposal{}, errors.New("base YTK ausente o inválida · revisá o restaurá la instancia original")
	}
	return Proposal{Config: c, Action: action}, nil
}

func (p Project) Enable(ctx context.Context, reviewed Proposal) error {
	current, err := p.Preview()
	if err != nil || current != reviewed {
		return errors.New("cambió la propuesta · revisá /memory on")
	}
	c := current.Config
	if err := os.MkdirAll(filepath.Dir(c.Database), 0700); err != nil {
		return err
	}
	y := YTK{Config: c}
	if err := y.version(ctx); err != nil {
		return err
	}
	if err := y.storage(ctx, "init", current.Action, "--dry-run"); err != nil {
		return err
	}
	if err := y.storage(ctx, "init", current.Action+"d", "--confirm", "--expect", current.Action); err != nil {
		return err
	}
	if err := y.Health(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c.Enabled = true
	return p.persist(c)
}
