// Package tools implements explicitly enabled local workspace capabilities.
package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	fileLimit   = 12 << 10
	outputLimit = 12 << 10
	entryLimit  = 1000
)

type Workspace struct {
	path string
	info fs.FileInfo
}

func Open(path string) (*Workspace, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		return nil, errors.New("workspace no disponible")
	}
	// Do not enable an entire volume as a workspace.
	if filepath.Dir(absolute) == absolute {
		return nil, errors.New("elegí una carpeta de proyecto, no la raíz del volumen")
	}
	return &Workspace{path: absolute, info: info}, nil
}

func (w *Workspace) Path() string { return w.path }

func (w *Workspace) root() (*os.Root, error) {
	root, err := os.OpenRoot(w.path)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(info, w.info) {
		root.Close()
		return nil, errors.New("el workspace cambió; volvé a seleccionarlo")
	}
	return root, nil
}

func blocked(name string) bool {
	s := strings.ToLower(name)
	return s == ".ytk-memory" || s == ".ytk-memory.json" ||
		s == ".git" || s == ".ssh" || s == ".aws" || s == ".gnupg" || s == ".npmrc" || s == ".netrc" ||
		s == ".env" || strings.HasPrefix(s, ".env.") || s == "credentials" || s == "credentials.json" ||
		strings.HasSuffix(s, ".pem") || strings.HasSuffix(s, ".key") || strings.HasSuffix(s, ".p12") ||
		strings.HasPrefix(s, ".gear-tmp-")
}

// localPath accepts slash-separated relative paths on every OS. Reject Windows
// aliases and alternate streams even on Unix for consistent policy.
func localPath(name string) error {
	if name == "." {
		return nil
	}
	if !utf8.ValidString(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
		return errors.New("ruta relativa inválida")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part || blocked(part) ||
			strings.ContainsAny(part, "<>\"|?*") || strings.IndexFunc(part, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return errors.New("ruta no permitida")
		}
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" ||
			(len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9') {
			return errors.New("ruta de dispositivo no permitida")
		}
	}
	return nil
}

// inspect refuses symlinks in every component. os.Root independently prevents
// symlink traversal outside its root even if a component changes.
func inspect(root *os.Root, name string, missingLeaf bool) (fs.FileInfo, error) {
	if err := localPath(name); err != nil {
		return nil, err
	}
	if name == "." {
		return root.Stat(".")
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
		if err != nil {
			if missingLeaf && i == len(parts)-1 && errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 || (i < len(parts)-1 && !info.IsDir()) {
			return nil, errors.New("enlace simbólico o componente no permitido")
		}
		if i == len(parts)-1 {
			return info, nil
		}
	}
	return nil, errors.New("ruta inválida")
}

func readText(root *os.Root, name string) (string, error) {
	info, err := inspect(root, name, false)
	if err != nil || !info.Mode().IsRegular() || info.Size() > fileLimit {
		return "", errors.New("archivo no disponible, no regular o demasiado grande")
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		return "", errors.New("el archivo cambió")
	}
	data, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
	if err != nil || len(data) > fileLimit || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", errors.New("archivo binario o demasiado grande")
	}
	return string(data), nil
}

func (w *Workspace) Read(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	root, err := w.root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	return readText(root, name)
}

// ProjectInstructions reads the root project instructions, if present.
func (w *Workspace) ProjectInstructions(ctx context.Context, directories ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	root, err := w.root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	paths := []string{"AGENTS.md"}
	if len(directories) > 0 && directories[0] != "" && directories[0] != "." {
		dir := directories[0]
		info, err := inspect(root, dir, false)
		if err != nil || !info.IsDir() {
			return "", errors.New("directorio de contexto inválido")
		}
		parts := strings.Split(dir, "/")
		if len(parts) > 16 {
			return "", errors.New("demasiados niveles de instrucciones")
		}
		for i := range parts {
			paths = append(paths, strings.Join(parts[:i+1], "/")+"/AGENTS.md")
		}
	}
	var combined strings.Builder
	for _, path := range paths {
		body, err := readInstructions(root, path)
		if err != nil {
			return "", err
		}
		if body != "" {
			combined.WriteString("\nÁmbito: " + path + "\n" + body + "\n")
		}
		if combined.Len() > 32<<10 {
			return "", errors.New("las instrucciones del proyecto superan 32 KiB")
		}
	}
	return combined.String(), nil
}

func readInstructions(root *os.Root, path string) (string, error) {
	info, err := inspect(root, path, true)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", nil
	}
	const maxInstructions = 16 << 10
	if !info.Mode().IsRegular() || info.Size() > maxInstructions {
		return "", errors.New("AGENTS.md debe ser un archivo regular de hasta 16 KiB")
	}
	text, err := readText(root, path)
	if len(text) > maxInstructions {
		return "", errors.New("AGENTS.md supera 16 KiB")
	}
	return text, err
}

func openDir(root *os.Root, name string) (*os.File, error) {
	info, err := inspect(root, name, false)
	if err != nil || !info.IsDir() {
		return nil, errors.New("directorio no disponible")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !actual.IsDir() || !os.SameFile(info, actual) {
		f.Close()
		return nil, errors.New("el directorio cambió")
	}
	return f, nil
}

type boundedText struct {
	text    strings.Builder
	limited bool
}

func (b *boundedText) add(s string) {
	if b.limited {
		return
	}
	if len(s) > outputLimit-64-b.text.Len() {
		b.limited = true
		return
	}
	b.text.WriteString(s)
}

func (b *boundedText) String() string {
	if b.limited {
		return b.text.String() + "\n[resultado parcial: límite alcanzado]"
	}
	return b.text.String()
}

func (w *Workspace) List(ctx context.Context, name string) (string, error) {
	root, err := w.root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	dir, err := openDir(root, name)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(entryLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	var out boundedText
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if i == entryLimit {
			out.limited = true
			break
		}
		if localPath(entry.Name()) != nil || entry.Type()&fs.ModeSymlink != 0 {
			continue
		}
		kind := "file"
		if entry.IsDir() {
			kind = "dir"
		} else if !entry.Type().IsRegular() {
			continue
		}
		out.add(fmt.Sprintf("%s %q\n", kind, entry.Name()))
	}
	return out.String(), nil
}

// Search uses literal, case-sensitive matching and a bounded tree traversal.
func (w *Workspace) Search(ctx context.Context, name, query string) (string, error) {
	if query == "" || len(query) > 1024 || strings.ContainsAny(query, "\r\n") {
		return "", errors.New("búsqueda inválida")
	}
	root, err := w.root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	var out boundedText
	visited := 0
	var walk func(string, int) error
	walk = func(dirName string, depth int) error {
		if depth > 16 || visited >= entryLimit || out.limited {
			out.limited = true
			return nil
		}
		dir, err := openDir(root, dirName)
		if err != nil {
			return err
		}
		defer dir.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, readErr := dir.ReadDir(64)
			for _, entry := range entries {
				if err := ctx.Err(); err != nil {
					return err
				}
				visited++
				if visited > entryLimit || out.limited {
					out.limited = true
					return nil
				}
				if localPath(entry.Name()) != nil || entry.Type()&fs.ModeSymlink != 0 {
					continue
				}
				child := entry.Name()
				if dirName != "." {
					child = dirName + "/" + child
				}
				if entry.IsDir() {
					if err := walk(child, depth+1); err != nil {
						return err
					}
				} else if entry.Type().IsRegular() {
					text, err := readText(root, child)
					if err != nil {
						continue
					}
					for i, line := range strings.Split(text, "\n") {
						if strings.Contains(line, query) {
							out.add(fmt.Sprintf("%q:%d: %s\n", child, i+1, line))
						}
					}
				}
			}
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			if readErr != nil {
				return readErr
			}
		}
	}
	if err := walk(name, 0); err != nil {
		return "", err
	}
	return out.String(), nil
}
