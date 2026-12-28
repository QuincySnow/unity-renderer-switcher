package main

import (
	"fmt"
	"os"
	"runtime"

	"unity-renderer-switcher/internal/bottles"
	"unity-renderer-switcher/internal/cli"
	"unity-renderer-switcher/internal/windows"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return runMainMenu()
	}
	switch args[0] {
	case "bottles":
		return bottles.Run(args[1:])
	case "windows":
		return windows.Run(args[1:])
	case "help", "-h", "--help":
		fmt.Print(cli.CombinedUsage)
		return 0
	}
	if runtime.GOOS == "windows" {
		return windows.Run(args)
	}
	return bottles.Run(args)
}
