//go:build windows

package clangfmt

import "testing"

// Windows 上调用 clang-format 时必须隐藏子进程控制台窗口，避免 GUI 下闪黑框。
func TestNewCommandHidesWindow(t *testing.T) {
	cmd := newCommand("clang-format.exe", "--version")
	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr 为空，子进程会弹出控制台窗口")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("期望 HideWindow=true")
	}
	const createNoWindow = 0x08000000
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("期望 CreationFlags 包含 CREATE_NO_WINDOW，实际=0x%x", cmd.SysProcAttr.CreationFlags)
	}
}
