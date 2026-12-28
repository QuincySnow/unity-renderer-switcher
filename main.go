package main

import (
	"fmt"
	"os"
	"runtime"
)

const combinedUsage = `Unity Renderer Switcher（单一 Go 入口）

无参数运行进入交互菜单：
  1. 为游戏安装 DXVK 并设置为 D3D11（默认链路，创建带 -force-d3d11 的启动快捷方式）
  2. 仅设置启动参数（Linux 走 Bottles；Windows 只创建启动快捷方式，不安装 DXVK）
  3. 查看当前状态
  4. 还原 / 移除本工具设置

Linux / Bottles:
  unity-renderer-switcher <游戏目录或exe> [--direct3d11|--dxvk] [--bottle 名称] [--program 程序名] [--data-dir 目录]
  unity-renderer-switcher <游戏目录或exe> --check [--bottle 名称] [--program 程序名] [--data-dir 目录]
  unity-renderer-switcher <游戏目录或exe> --restore [--bottle 名称] [--program 程序名] [--data-dir 目录]

Windows:
  UnityRenderer.exe [1|2|3|4] [游戏目录或exe]
  UnityRenderer.exe --game 路径 --action Check|Dx11|Dxvk|DxvkLog|Restore|Launch|InstallDxvk|SetLaunch [--log-path 路径] [--seconds N]

也可显式指定子命令：bottles ... 或 windows ...
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return runMainMenu()
	}
	switch args[0] {
	case "bottles":
		return runBottles(args[1:])
	case "windows":
		return runWindows(args[1:])
	case "help", "-h", "--help":
		fmt.Print(combinedUsage)
		return 0
	}
	if runtime.GOOS == "windows" {
		return runWindows(args)
	}
	return runBottles(args)
}
