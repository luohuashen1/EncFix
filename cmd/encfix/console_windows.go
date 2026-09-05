//go:build windows

package main

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// attachParentProcess 表示"附加到父进程的控制台"（ATTACH_PARENT_PROCESS）。
const attachParentProcess = ^uint32(0)

// attachConsole 以 windowsgui 子系统运行时，若存在父控制台则接管以便 CLI 输出可见。
func attachConsole() {
	// golang.org/x/sys/windows 未导出 AttachConsole，故直接调 kernel32!AttachConsole。
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole := kernel32.NewProc("AttachConsole")
	r1, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if r1 == 0 {
		return // 无父控制台（如双击启动），保持现状
	}
	if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil {
		os.Stdout = os.NewFile(uintptr(h), "stdout")
	}
	if h, err := syscall.GetStdHandle(syscall.STD_ERROR_HANDLE); err == nil {
		os.Stderr = os.NewFile(uintptr(h), "stderr")
	}
}
