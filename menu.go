package main

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strings"
)

func askInteractiveGame(reader *bufio.Reader) (string, bool) {
	game := strings.TrimSpace(prompt(reader, "输入游戏目录或 exe 路径: "))
	if game == "" {
		fmt.Fprintln(os.Stderr, "未输入游戏路径，未修改。")
		return "", false
	}
	return strings.Trim(game, `"'`), true
}

func askBottleName(reader *bufio.Reader) string {
	return strings.TrimSpace(prompt(reader, "Bottle 名称（留空自动查找）: "))
}

func runMainMenu() int {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Unity Renderer Switcher")
	fmt.Println("1. 为游戏安装 DXVK 并设置为 D3D11（默认链路）")
	fmt.Println("2. 仅设置启动参数（Linux: Bottles；Windows: 启动快捷方式）")
	fmt.Println("3. 查看当前状态")
	fmt.Println("4. 还原 / 移除本工具设置")
	for {
		choice := strings.TrimSpace(prompt(reader, "选择 1-4 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		switch choice {
		case "1":
			game, ok := askInteractiveGame(reader)
			if !ok {
				return 3
			}
			return processWindowsInstall(game)
		case "2":
			if runtime.GOOS == "windows" {
				game, ok := askInteractiveGame(reader)
				if !ok {
					return 3
				}
				return processWindowsLaunchOnly(game)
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
	game, ok := askInteractiveGame(reader)
	if !ok {
		return 3
	}
	return runBottlesAction(bottlesOptions{
		game:   game,
		action: "add",
		bottle: askBottleName(reader),
	})
}

func runStatusMenu(reader *bufio.Reader) int {
	fmt.Println("1. Windows DXVK / 默认 D3D11 启动链路")
	fmt.Println("2. Linux Bottles 启动参数")
	for {
		choice := strings.TrimSpace(prompt(reader, "选择 1-2 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		if choice != "1" && choice != "2" {
			fmt.Println("请输入 1 或 2。")
			continue
		}
		game, ok := askInteractiveGame(reader)
		if !ok {
			return 3
		}
		if choice == "2" {
			return runBottlesAction(bottlesOptions{game: game, action: "check", bottle: askBottleName(reader)})
		}
		return checkWindowsStatus(game)
	}
}

func runRestoreMenu(reader *bufio.Reader) int {
	fmt.Println("1. Windows：移除 DXVK 并还原备份 / 快捷方式")
	fmt.Println("2. Linux Bottles：恢复原启动参数")
	for {
		choice := strings.TrimSpace(prompt(reader, "选择 1-2 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		if choice != "1" && choice != "2" {
			fmt.Println("请输入 1 或 2。")
			continue
		}
		game, ok := askInteractiveGame(reader)
		if !ok {
			return 3
		}
		if choice == "2" {
			return runBottlesAction(bottlesOptions{game: game, action: "restore", bottle: askBottleName(reader)})
		}
		return restoreWindowsGame(game)
	}
}
