package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

const commandTimeout = 30 * time.Second

// ConfigureChild applies Gear's platform cancellation policy to a child
// created with exec.CommandContext, before calling Start.
func ConfigureChild(cmd *exec.Cmd) { configureProcess(cmd) }

// captureOutput keeps draining both pipes but never retains more than the cap.
type captureOutput struct {
	mu      sync.Mutex
	data    []byte
	limited bool
}

func (b *captureOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := min(len(p), outputLimit-len(b.data)-64)
	b.data = append(b.data, p[:n]...)
	b.limited = b.limited || n < len(p)
	return len(p), nil
}

func (b *captureOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := strings.ToValidUTF8(string(b.data), "?")
	if b.limited {
		s += "\n[salida truncada]"
	}
	return s
}

// Avoid forwarding application credentials and other ambient environment
// variables to child processes. This is not an operating-system sandbox.
func commandEnv() []string {
	var result []string
	for _, key := range []string{"PATH", "SystemRoot", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL", "PATHEXT"} {
		if value, ok := os.LookupEnv(key); ok {
			result = append(result, key+"="+value)
		}
	}
	return result
}

func (w *Workspace) PrepareCommand(ctx context.Context, program string, argv []string) (agent.PreparedTool, error) {
	if err := ctx.Err(); err != nil {
		return agent.PreparedTool{}, err
	}
	if program == "" || program == "." || program == ".." || strings.ContainsAny(program, "/\\:") || strings.ContainsRune(program, 0) {
		return agent.PreparedTool{}, errors.New("indicá un ejecutable por nombre, sin ruta")
	}
	executable, err := exec.LookPath(program)
	if err != nil || !filepath.IsAbs(executable) {
		return agent.PreparedTool{}, errors.New("ejecutable no disponible en PATH absoluto")
	}
	args := append([]string(nil), argv...)
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return agent.PreparedTool{}, errors.New("argumento inválido")
		}
	}
	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() {
		return agent.PreparedTool{}, errors.New("ejecutable no disponible")
	}
	preview := fmt.Sprintf("COMANDO SIN SANDBOX — puede leer o modificar fuera del workspace y usar la red.\nDirectorio: %q\nEjecutable: %q\nArgumentos: %q\nTimeout: %s", w.path, executable, args, commandTimeout)
	return agent.PreparedTool{
		Preview: preview,
		Run: func(ctx context.Context) (string, error) {
			root, err := w.root()
			if err != nil {
				return "", err
			}
			root.Close()
			current, err := os.Stat(executable)
			if err != nil || !os.SameFile(info, current) || info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) {
				return "", errors.New("el ejecutable cambió desde la aprobación")
			}
			return w.runCommand(ctx, executable, args, commandTimeout)
		},
	}, nil
}

func (w *Workspace) runCommand(ctx context.Context, executable string, args []string, timeout time.Duration) (string, error) {
	run, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(run, executable, args...)
	cmd.Dir = w.path
	cmd.Env = commandEnv()
	cmd.WaitDelay = 2 * time.Second
	configureProcess(cmd)
	var output captureOutput
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	if run.Err() != nil {
		return "Comando cancelado o con timeout; verificá posibles efectos.\n" + output.String(), run.Err()
	}
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return fmt.Sprintf("Código de salida %d\n%s", exit.ExitCode(), output.String()), err
		}
		return "No se pudo completar el comando.", err
	}
	return "Código de salida 0\n" + output.String(), nil
}
