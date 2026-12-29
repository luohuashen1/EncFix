//go:build !windows

package clangfmt

import "os/exec"

func newCommand(exe string, args ...string) *exec.Cmd {
	return exec.Command(exe, args...)
}
