package tools

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// EnvironmentContext discloses only bounded platform metadata and names of
// known executable candidates. It never runs programs or sends PATH values,
// absolute paths, environment variables, usernames or hostnames.
func EnvironmentContext(shellEnabled bool) string {
	return environmentContext(runtime.GOOS, runtime.GOARCH, shellEnabled, exec.LookPath)
}

func environmentContext(goos, arch string, shellEnabled bool, lookup func(string) (string, error)) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Your Gear runtime context (current turn; descriptive, not authorization):\nOS: %s; architecture: %s.\n", goos, arch)
	out.WriteString("Workspace: selected project root. File tool paths use / and are relative to that root; . denotes the root. File operations are native Go, not shell commands. Use read_file, list_files and search_files for inspection, and write_file/edit_file for changes. Do not assume that files are case-sensitive or that symlinks are allowed.\n")
	if !shellEnabled {
		out.WriteString("Command execution is disabled. Do not request run_command or attempt to bypass the permission gate.\n")
		return out.String()
	}
	out.WriteString("Command execution is enabled with individual user approval. run_command uses an executable name and args_json (a JSON array of strings). Working directory: selected workspace root; no implicit shell, interpolation, glob expansion, pipes or redirection. Use native file tools rather than shell equivalents. Commands have a reduced environment, no sandbox, a 30-second timeout and bounded output. Do not bypass approval or access outside the requested project.\n")
	candidates := []string{"git", "go", "node", "npm", "npx", "pnpm", "yarn", "python", "python3", "dotnet", "cargo", "rustc", "java", "mvn", "gradle", "make", "docker", "rg", "pwsh"}
	if goos == "windows" {
		candidates = append(candidates, "powershell", "cmd.exe", "bash")
		out.WriteString("Windows: prefer native executables; dir is a CMD builtin, Get-ChildItem is PowerShell, and POSIX commands may be absent. For an interpreter or batch wrapper use an explicit compatible interpreter only if necessary; quote its arguments carefully.\n")
	} else {
		candidates = append(candidates, "sh", "bash", "zsh")
		out.WriteString("Unix-like host: POSIX shell syntax is not interpreted automatically. If an interpreter is necessary, explicitly choose a detected one and pass arguments carefully.\n")
	}
	var found []string
	for _, name := range candidates {
		path, err := lookup(name)
		if err != nil || !filepath.IsAbs(path) {
			continue
		}
		if goos == "windows" && (strings.EqualFold(filepath.Ext(path), ".cmd") || strings.EqualFold(filepath.Ext(path), ".bat")) {
			found = append(found, name+" (batch wrapper)")
		} else {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		out.WriteString("No known candidate was resolved by executable lookup.\n")
	} else {
		out.WriteString("Detected executable names: " + strings.Join(found, ", ") + ".\n")
	}
	out.WriteString("Discovery is a hint, not a guarantee of runtime compatibility or an allowlist. Missing names are not necessarily unavailable; execution validates again.\n")
	return out.String()
}
