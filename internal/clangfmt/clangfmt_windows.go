//go:build windows

package clangfmt

import (
	"os/exec"
	"syscall"
)

// newCommand 构造 clang-format 调用命令；Windows 下隐藏控制台窗口，
// 避免 GUI 进程调用控制台子程序时闪现 cmd 黑框。
func newCommand(exe string, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}
