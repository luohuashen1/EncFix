package main

import (
	"os"

	"encfix/internal/cli"
	"encfix/internal/gui"
)

func main() {
	if len(os.Args) > 1 {
		attachConsole() // windowsgui 子系统下把输出接到父控制台
		os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	gui.Run()
}
