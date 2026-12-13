package tools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

type snapshot struct {
	info fs.FileInfo
	text string
}

func capture(root *os.Root, name string) (snapshot, error) {
	info, err := inspect(root, name, true)
	if err != nil {
		return snapshot{}, err
	}
	if info == nil {
		return snapshot{}, nil
	}
	text, err := readText(root, name)
	if err != nil {
		return snapshot{}, err
	}
	return snapshot{info: info, text: text}, nil
}

func sameSnapshot(a, b snapshot) bool {
	if a.info == nil || b.info == nil {
		return a.info == nil && b.info == nil
	}
	return os.SameFile(a.info, b.info) && a.info.Mode() == b.info.Mode() && a.text == b.text
}

// diff renders every changed line, with quoting to make invisible characters
// and line endings reviewable. It intentionally rejects no-op edits.
func diff(name string, before snapshot, after string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Archivo: %q\n", name)
	if before.info == nil {
		out.WriteString("Crear archivo nuevo\n")
	} else {
		out.WriteString("Reemplazar archivo existente\n")
	}
	oldLines, newLines := strings.SplitAfter(before.text, "\n"), strings.SplitAfter(after, "\n")
	first := 0
	for first < len(oldLines) && first < len(newLines) && oldLines[first] == newLines[first] {
		first++
	}
	oldEnd, newEnd := len(oldLines), len(newLines)
	for oldEnd > first && newEnd > first && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}
	fmt.Fprintf(&out, "@@ desde línea %d @@\n", first+1)
	for _, line := range oldLines[first:oldEnd] {
		fmt.Fprintf(&out, "- %q\n", line)
	}
	for _, line := range newLines[first:newEnd] {
		fmt.Fprintf(&out, "+ %q\n", line)
	}
	return out.String()
}

func (w *Workspace) PrepareChange(ctx context.Context, name, content string, old *string) (agent.PreparedTool, error) {
	if name == "." || ctx.Err() != nil {
		return agent.PreparedTool{}, errors.New("cambio no disponible")
	}
	root, err := w.root()
	if err != nil {
		return agent.PreparedTool{}, err
	}
	defer root.Close()
	before, err := capture(root, name)
	if err != nil {
		return agent.PreparedTool{}, err
	}
	after := content
	if old != nil {
		if before.info == nil || *old == "" || strings.Count(before.text, *old) != 1 {
			return agent.PreparedTool{}, errors.New("la edición requiere una coincidencia exacta y única")
		}
		after = strings.Replace(before.text, *old, content, 1)
	}
	if len(after) > fileLimit || !utf8.ValidString(after) || strings.ContainsRune(after, 0) || (before.info != nil && before.text == after) {
		return agent.PreparedTool{}, errors.New("contenido inválido, demasiado grande o sin cambios")
	}
	preview := diff(name, before, after)
	if len(preview) > 64<<10 {
		return agent.PreparedTool{}, errors.New("diff demasiado grande para revisar")
	}
	return agent.PreparedTool{
		Preview: preview,
		Run: func(ctx context.Context) (string, error) {
			return w.apply(ctx, name, before, after)
		},
	}, nil
}

func (w *Workspace) apply(ctx context.Context, name string, before snapshot, after string) (string, error) {
	root, err := w.root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	current, err := capture(root, name)
	if err != nil || !sameSnapshot(before, current) {
		return "", errors.New("el archivo cambió desde la aprobación; solicitá otro diff")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	temp := path.Join(path.Dir(name), ".gear-tmp-"+hex.EncodeToString(nonce[:]))
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer root.Remove(temp)
	mode := fs.FileMode(0600)
	if before.info != nil {
		mode = before.info.Mode().Perm()
	}
	_, writeErr := f.WriteString(after)
	chmodErr := f.Chmod(mode)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, chmodErr, syncErr, closeErr); err != nil {
		return "", err
	}
	current, err = capture(root, name)
	if err != nil || !sameSnapshot(before, current) {
		return "", errors.New("el archivo cambió durante la preparación")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := root.Rename(temp, name); err != nil {
		return "", err
	}
	return fmt.Sprintf("Cambio aplicado: %q", name), nil
}
