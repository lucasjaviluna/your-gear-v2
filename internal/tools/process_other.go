//go:build !linux && !darwin

package tools

import "os/exec"

// CommandContext terminates the direct child on these platforms. Descendant
// containment is not guaranteed; callers must not treat this as a sandbox.
func configureProcess(_ *exec.Cmd) {}
