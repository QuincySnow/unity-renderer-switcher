package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strings"

	"unity-renderer-switcher/internal/bottles"
	"unity-renderer-switcher/internal/cli"
	"unity-renderer-switcher/internal/windows"
)

func runMainMenu() int {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Unity Renderer Switcher")
	fmt.Println("1. 为游戏安装 DXVK 并设置为 D3D11（默认链路，禁用全屏优化）")
	fmt.Println("2. 仅设置启动参数（Linux: Bottles；Windows: 快捷方式 + 禁用全屏优化）")
	fmt.Println("3. 查看当前状态")
	fmt.Println("4. 还原 / 移除本工具设置")
	for {
		choice := strings.TrimSpace(cli.Prompt(reader, "选择 1-4 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		switch choice {
		case "1":
			game, ok := cli.AskInteractiveGame(reader)
			if !ok {
				return 3
			}
			return windows.ProcessInstall(game)
		case "2":
			if runtime.GOOS == "windows" {
				game, ok := cli.AskInteractiveGame(reader)
				if !ok {
					return 3
				}
				return windows.ProcessLaunchOnly(game)
			}
			return runBottlesSetLaunch(reader)
		case "3":
			return runStatusMenu(reader)
		case "4":
			return runRestoreMenu(reader)
		default:
			fmt.Println("请输入 1、2、3 或 4。")
		}
	}
}

func runBottlesSetLaunch(reader *bufio.Reader) int {
	game, ok := cli.AskInteractiveGame(reader)
	if !ok {
		return 3
	}
	return bottles.SetLaunch(game, cli.AskBottleName(reader))
}

func runStatusMenu(reader *bufio.Reader) int {
	fmt.Println("1. Windows DXVK / 默认 D3D11 启动链路")
	fmt.Println("2. Linux Bottles 启动参数")
	for {
		choice := strings.TrimSpace(cli.Prompt(reader, "选择 1-2 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		if choice != "1" && choice != "2" {
			fmt.Println("请输入 1 或 2。")
			continue
		}
		game, ok := cli.AskInteractiveGame(reader)
		if !ok {
			return 3
		}
		if choice == "2" {
			return bottles.Check(game, cli.AskBottleName(reader))
		}
		return windows.CheckStatus(game)
	}
}

func runRestoreMenu(reader *bufio.Reader) int {
	fmt.Println("1. Windows：移除 DXVK 并还原备份 / 快捷方式")
	fmt.Println("2. Linux Bottles：恢复原启动参数")
	for {
		choice := strings.TrimSpace(cli.Prompt(reader, "选择 1-2 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		if choice != "1" && choice != "2" {
			fmt.Println("请输入 1 或 2。")
			continue
		}
		game, ok := cli.AskInteractiveGame(reader)
		if !ok {
			return 3
		}
		if choice == "2" {
			return bottles.Restore(game, cli.AskBottleName(reader))
		}
		return windows.RestoreGame(game)
	}
}
