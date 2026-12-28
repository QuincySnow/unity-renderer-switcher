package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type dllHash struct {
	name string
	sum  string
}

var defaultDXVKHashes = []dllHash{
	{name: "d3d11.dll", sum: "6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a"},
	{name: "dxgi.dll", sum: "eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbb9ff6eac26e401"},
}

func runWindows(args []string) int {
	reader := bufio.NewReader(os.Stdin)
	if len(args) == 0 {
		return runMainMenu()
	}
	if args[0] == "1" || args[0] == "2" || args[0] == "3" || args[0] == "4" {
		action := args[0]
		game := ""
		if len(args) > 1 {
			game = args[1]
		}
		if game == "" {
			game = askGamePath(reader)
		}
		switch action {
		case "1":
			return processWindowsInstall(game)
		case "2":
			return processWindowsLaunchOnly(game)
		case "3":
			return checkWindowsStatus(game)
		default:
			return restoreWindowsGame(game)
		}
	}
	if strings.HasPrefix(args[0], "-") {
		return runWindowsFlags(args)
	}
	fmt.Fprintln(os.Stderr, "用法错误：windows 需要 1|2|3|4 或 --game/--action 参数。")
	return 2
}

func runWindowsFlags(args []string) int {
	var game, action, logPath string
	seconds := 1
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := arg, "", false
		if idx := strings.Index(arg, "="); idx >= 0 {
			name, value, hasValue = arg[:idx], arg[idx+1:], true
		}
		key := strings.ToLower(strings.TrimLeft(name, "-"))
		takeValue := func() (string, error) {
			if hasValue {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("用法错误：%s 需要一个参数。", name)
			}
			i++
			return args[i], nil
		}
		switch key {
		case "h", "help":
			fmt.Print(combinedUsage)
			return 0
		case "game":
			v, err := takeValue()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			game = v
		case "action":
			v, err := takeValue()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			action = v
		case "log-path", "logpath":
			v, err := takeValue()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			logPath = v
		case "seconds":
			v, err := takeValue()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				fmt.Fprintln(os.Stderr, "用法错误：seconds 需要整数。")
				return 2
			}
			seconds = n
		default:
			fmt.Fprintf(os.Stderr, "用法错误：未知参数 %s\n", arg)
			return 2
		}
	}
	if game == "" || action == "" {
		fmt.Fprintln(os.Stderr, "用法错误：需要 --game 和 --action。")
		return 2
	}
	return runWindowsAction(game, action, logPath, seconds)
}

func prompt(reader *bufio.Reader, text string) string {
	fmt.Print(text)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimRight(line, "\r\n")
}

func executableDir() string {
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		return filepath.Dir(exe)
	}
	wd, _ := os.Getwd()
	return wd
}

func askGamePath(reader *bufio.Reader) string {
	root := executableDir()
	first := filepath.Join(root, "GCP_dlsite_trial_v011025")
	if isFile(filepath.Join(first, "GoldenCatPrincess.exe")) {
		return first
	}
	parent := filepath.Dir(root)
	if isDir(filepath.Join(parent, "GoldenCatPrincess_Data")) {
		return parent
	}
	return strings.TrimSpace(prompt(reader, "输入游戏目录或 exe 路径: "))
}

func resolveWindowsGame(game string) (exe, dir string, code int, ok bool) {
	game = strings.ReplaceAll(game, "\"", "")
	if game == "" {
		fmt.Println("未找到提供的路径或标准 Unity 项目入口，未改动。")
		return "", "", 3, false
	}
	if _, err := os.Stat(game); err != nil {
		fmt.Println("路径不存在：" + game)
		return "", "", 0, false
	}
	cands := findNativeExes(game)
	if len(cands) != 1 {
		fmt.Printf("Found %d recognizable standard Unity entry exe(s). Give a directory with one game or specify its exe.\n", len(cands))
		return "", "", 3, false
	}
	exe = cands[0]
	dir = filepath.Dir(exe)
	if err := checkWindowsPE(exe); err != nil {
		if errors.Is(err, errNotX86) {
			fmt.Fprintln(os.Stderr, "不是 x86/x64 Windows PE，未修改。")
		} else {
			fmt.Fprintln(os.Stderr, "不是 Windows PE，未修改。")
		}
		return "", "", 3, false
	}
	fmt.Println("Unity:", exe)
	return exe, dir, 0, true
}

func processWindowsInstall(game string) int {
	exe, dir, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	if err := setupDefaultWindowsChain(dir, exe); err != nil {
		fmt.Fprintln(os.Stderr, "设置失败："+err.Error())
		return 1
	}
	return 0
}

func setupDefaultWindowsChain(gameDir, exe string) error {
	if err := installLatestDXVK(gameDir, exe); err != nil {
		return err
	}
	if err := setDefaultWindowsLaunch(gameDir, exe); err != nil {
		return fmt.Errorf("DXVK 已安装，但设置默认启动参数失败：%w", err)
	}
	return nil
}

func processWindowsLaunchOnly(game string) int {
	exe, dir, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	if err := setDefaultWindowsLaunch(dir, exe); err != nil {
		fmt.Fprintln(os.Stderr, "设置启动参数失败："+err.Error())
		return 1
	}
	fmt.Println("仅设置启动参数，未下载或安装 DXVK。")
	return 0
}

func setDefaultWindowsLaunch(gameDir, exe string) error {
	base := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	shortcutName := base + "_D3D11.lnk"
	shortcutPath := filepath.Join(gameDir, shortcutName)
	args := []string{flagD3D11}
	manifest, err := readDXVKManifest(gameDir)
	if errors.Is(err, os.ErrNotExist) {
		manifest = dxvkManifest{Files: map[string]string{}}
	} else if err != nil {
		return err
	}
	if manifest.Shortcut != "" && manifest.Shortcut != shortcutName {
		if err := removeManifestShortcut(gameDir, manifest); err != nil {
			return err
		}
	}
	if err := writeWindowsShortcut(shortcutPath, exe, gameDir, args); err != nil {
		return err
	}
	manifest.Shortcut = shortcutName
	manifest.LaunchArgs = args
	if err := writeDXVKManifest(gameDir, manifest); err != nil {
		return err
	}
	fmt.Printf("已设置默认 D3D11 启动参数：%s\n", strings.Join(args, " "))
	fmt.Printf("已创建启动快捷方式：%s\n", shortcutPath)
	if len(manifest.Files) > 0 {
		fmt.Println("之后通过该快捷方式打开游戏，默认使用 D3D11 + DXVK 链路。")
	} else {
		fmt.Println("之后通过该快捷方式打开游戏，默认使用 D3D11 启动参数（未安装 DXVK）。")
	}
	return nil
}

func checkWindowsStatus(game string) int {
	_, dir, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	manifest, merr := readDXVKManifest(dir)
	if merr == nil {
		if manifest.Version != "" {
			fmt.Printf("DXVK 记录：%s\n", manifest.Version)
		} else {
			fmt.Println("DXVK 记录：未安装（仅设置启动参数）")
		}
		for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
			path := filepath.Join(dir, name)
			got, err := fileSHA256(path)
			if err != nil {
				fmt.Printf("  %s: 未安装\n", name)
				continue
			}
			if want := manifest.Files[name]; want != "" {
				if strings.EqualFold(got, want) {
					fmt.Printf("  %s: 已安装（SHA256 匹配）\n", name)
				} else {
					fmt.Printf("  %s: 已存在但 SHA256 不匹配：%s\n", name, got)
				}
			} else {
				fmt.Printf("  %s: 未由本工具安装（SHA256：%s）\n", name, got)
			}
		}
		if manifest.Shortcut != "" && safeShortcutName(manifest.Shortcut) {
			sp := filepath.Join(dir, manifest.Shortcut)
			if isFile(sp) {
				fmt.Printf("默认启动参数：%s（快捷方式：%s）\n", strings.Join(manifest.LaunchArgs, " "), sp)
			} else {
				fmt.Printf("默认启动快捷方式缺失：%s\n", sp)
			}
		} else {
			fmt.Println("默认启动参数：未设置")
		}
	} else if errors.Is(merr, os.ErrNotExist) {
		fmt.Println("DXVK 记录：未安装")
		for _, target := range defaultDXVKHashes {
			path := filepath.Join(dir, target.name)
			got, err := fileSHA256(path)
			if err != nil {
				fmt.Printf("  %s: 未安装\n", target.name)
			} else if strings.EqualFold(got, target.sum) {
				fmt.Printf("  %s: 已安装（DXVK 哈希匹配）\n", target.name)
			} else {
				fmt.Printf("  %s: 已存在（SHA256：%s）\n", target.name, got)
			}
		}
		fmt.Println("默认启动参数：未设置")
	} else {
		fmt.Println("读取 DXVK 记录失败：" + merr.Error())
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		if isFile(filepath.Join(dir, name+".unity-renderer.bak")) {
			fmt.Printf("备份：%s.unity-renderer.bak 存在\n", name)
		}
	}
	return 0
}

func restoreWindowsGame(game string) int {
	_, dir, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	return restoreWindowsAt(dir)
}

func restoreWindowsAt(dir string) int {
	if _, err := os.Stat(filepath.Join(dir, dxvkManifestFile)); errors.Is(err, os.ErrNotExist) {
		if err := cleanupDXVK(dir, defaultDXVKHashes); err != nil {
			fmt.Fprintln(os.Stderr, "恢复失败："+err.Error())
			return 1
		}
	}
	if err := restoreDXVKBackups(dir); err != nil {
		fmt.Fprintln(os.Stderr, "恢复失败："+err.Error())
		return 1
	}
	fmt.Println("已还原 / 移除本工具的 Windows DXVK 与默认启动设置。")
	return 0
}

func windowsDXVKInfo() int {
	fmt.Println("DXVK→Vulkan 模式需要实际加载的 DXVK 日志证据（不是只看工具返回）。")
	fmt.Println("本工具不内嵌 DXVK；可选择主菜单 1 或 --action InstallDxvk 从 GitHub 下载并安装最新 DXVK。")
	return 0
}

func cleanupDXVK(dir string, targets []dllHash) error {
	sumsByName := map[string][]string{}
	var names []string
	for _, target := range targets {
		if _, ok := sumsByName[target.name]; !ok {
			names = append(names, target.name)
		}
		sumsByName[target.name] = append(sumsByName[target.name], target.sum)
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		got, err := fileSHA256(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		matched := false
		for _, sum := range sumsByName[name] {
			if strings.EqualFold(got, sum) {
				matched = true
				break
			}
		}
		if !matched {
			fmt.Printf("未移除已有 %s（SHA256 不匹配：%s）\n", name, got)
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		fmt.Printf("已移除 %s (DXVK)\n", name)
	}
	return nil
}

func findNativeExes(path string) []string {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		var result []string
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if strings.HasPrefix(lower, "unitycrashhandler") ||
				strings.HasPrefix(lower, "unityinstaller") ||
				strings.HasPrefix(lower, "uninstall") ||
				strings.HasPrefix(lower, "unityvulcan") {
				continue
			}
			base := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			if hasUnityLayout(path, base) {
				result = append(result, filepath.Join(path, entry.Name()))
			}
		}
		sort.Strings(result)
		return result
	}
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil
	}
	dir := filepath.Dir(path)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if hasUnityLayout(dir, base) {
		return []string{path}
	}
	return nil
}

func runWindowsAction(game, action, logPath string, seconds int) int {
	switch strings.ToLower(action) {
	case "check":
		action = "Check"
	case "dx11":
		action = "Dx11"
	case "dxvk":
		action = "Dxvk"
	case "dxvklog":
		action = "DxvkLog"
	case "restore":
		action = "Restore"
	case "launch":
		action = "Launch"
	case "installdxvk", "dxvkinstall":
		action = "InstallDxvk"
	case "setlaunch", "launchargs", "launchparams":
		action = "SetLaunch"
	default:
		fmt.Fprintf(os.Stderr, "未知 Action：%s（可用 Check,Dx11,Dxvk,DxvkLog,Restore,Launch,InstallDxvk,SetLaunch）\n", action)
		return 2
	}
	cands := findNativeExes(game)
	if len(cands) != 1 {
		fmt.Printf("Found %d recognizable standard Unity entry exe(s). Give a directory with one game or specify its exe.\n", len(cands))
		return 3
	}
	exe := cands[0]
	dir := filepath.Dir(exe)
	switch action {
	case "Restore":
		return restoreWindowsAt(dir)
	case "InstallDxvk":
		if err := setupDefaultWindowsChain(dir, exe); err != nil {
			fmt.Fprintln(os.Stderr, "设置失败："+err.Error())
			return 1
		}
		return 0
	case "SetLaunch":
		if err := setDefaultWindowsLaunch(dir, exe); err != nil {
			fmt.Fprintln(os.Stderr, "设置启动参数失败："+err.Error())
			return 1
		}
		fmt.Println("仅设置启动参数，未下载或安装 DXVK。")
		return 0
	case "Check":
		fmt.Println(exe)
		return 0
	case "Dx11":
		fmt.Printf("Confirm native D3D11 setup for: %s\n", exe)
		return 0
	case "Dxvk":
		return windowsDXVKInfo()
	case "DxvkLog":
		if logPath == "" {
			home, _ := os.UserHomeDir()
			logPath = filepath.Join(home, "Documents", "Unity", "Company", "Product")
			fmt.Println("LogPath not supplied. Use -LogPath for actual DXVK log.")
			return 0
		}
		fmt.Println("LogPath:", logPath)
		return 0
	case "Launch":
		cmd := exec.Command(exe, flagD3D11)
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "启动失败："+err.Error())
			return 1
		}
		fmt.Printf("已启动：%s %s\n", exe, flagD3D11)
		return 0
	default:
		return 2
	}
}
