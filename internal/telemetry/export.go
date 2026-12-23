package telemetry

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Export is called only by the explicit local command. The destination and
// filename are controlled by Gear, never by the workspace or provider.
func (r Report) Export() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return r.write(filepath.Join(dir, "your-gear"))
}

func (r Report) write(dir string) (string, error) {
	if len(r.Turns) == 0 {
		return "", errors.New("sin métricas")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.Mkdir("exports", 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := root.Lstat("exports")
	if err != nil || !info.IsDir() {
		return "", errors.New("directorio de exportación inválido")
	}
	name := filepath.Join("exports", "gear-metrics-"+rand.Text()+".json")
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := errors.Join(enc.Encode(r), f.Close()); err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return filepath.Join(dir, name), nil
}
