package windows

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"unity-renderer-switcher/internal/cli"
	"unity-renderer-switcher/internal/compat"
	"unity-renderer-switcher/internal/dxvk"
	"unity-renderer-switcher/internal/fsutil"
	"unity-renderer-switcher/internal/shortcut"
	"unity-renderer-switcher/internal/unity"
	"unity-renderer-switcher/internal/unreal"
)

const flagD3D11 = "-force-d3d11"

func Run(args []string) int {
	reader := bufio.NewReader(os.Stdin)
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法错误：windows 需要 1|2|3|4 或 --game/--action 参数。")
		return 2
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
			return ProcessInstall(game)
		case "2":
			return ProcessLaunchOnly(game)
		case "3":
			return CheckStatus(game)
		default:
			return RestoreGame(game)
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
			fmt.Print(cli.CombinedUsage)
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
	if unity.IsFile(filepath.Join(first, "GoldenCatPrincess.exe")) {
		return first
	}
	parent := filepath.Dir(root)
	if unity.IsDir(filepath.Join(parent, "GoldenCatPrincess_Data")) {
		return parent
	}
	return strings.TrimSpace(cli.Prompt(reader, "输入游戏目录或 exe 路径: "))
}

// resolvedGame is an entry exe plus the directories the tool works in.
// InstallDir holds the game exe and DXVK DLLs; RootDir is where the launch
// shortcut is placed (the same folder for Unity, the package root for Unreal).
type resolvedGame struct {
	Engine     string
	Exe        string
	InstallDir string
	RootDir    string
	Args       []string
}

func checkWindowsExe(exe string) (int, bool) {
	if err := unity.CheckWindowsPE(exe); err != nil {
		if errors.Is(err, unity.ErrNotX86) {
			fmt.Fprintln(os.Stderr, "不是 x86/x64 Windows PE，未修改。")
		} else {
			fmt.Fprintln(os.Stderr, "不是 Windows PE，未修改。")
		}
		return 3, false
	}
	return 0, true
}

func resolveWindowsGame(game string) (resolvedGame, int, bool) {
	game = strings.ReplaceAll(game, "\"", "")
	if game == "" {
		fmt.Println("未找到提供的路径或标准 Unity/Unreal 项目入口，未改动。")
		return resolvedGame{}, 3, false
	}
	if _, err := os.Stat(game); err != nil {
		fmt.Println("路径不存在：" + game)
		return resolvedGame{}, 0, false
	}
	cands := unity.FindNativeExes(game)
	if len(cands) == 1 {
		exe := cands[0]
		if code, ok := checkWindowsExe(exe); !ok {
			return resolvedGame{}, code, false
		}
		dir := filepath.Dir(exe)
		fmt.Println("Unity:", exe)
		return resolvedGame{Engine: "Unity", Exe: exe, InstallDir: dir, RootDir: dir, Args: []string{flagD3D11}}, 0, true
	}
	if len(cands) == 0 {
		if info, ok := unreal.Detect(game); ok {
			if !info.SupportsD3D11 {
				fmt.Println("Unreal:", info.Exe)
				fmt.Println("未检测到 DirectX 11 (PCD3D_SM5) 着色器数据，判定不支持 D3D11，跳过（未修改任何文件）。")
				return resolvedGame{}, 0, false
			}
			if code, ok := checkWindowsExe(info.Exe); !ok {
				return resolvedGame{}, code, false
			}
			fmt.Println("Unreal:", info.Exe)
			fmt.Println("已检测到 DirectX 11 (PCD3D_SM5) 着色器数据：", info.SM5Evidence)
			return resolvedGame{Engine: "Unreal", Exe: info.Exe, InstallDir: info.InstallDir, RootDir: info.RootDir, Args: info.Args}, 0, true
		}
	}
	fmt.Printf("Found %d recognizable Unity/Unreal entry exe(s). Give a directory with one game or specify its exe.\n", len(cands))
	return resolvedGame{}, 3, false
}

func ProcessInstall(game string) int {
	g, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	if err := setupDefaultWindowsChain(g); err != nil {
		fmt.Fprintln(os.Stderr, "设置失败："+err.Error())
		return 1
	}
	return 0
}

func setupDefaultWindowsChain(g resolvedGame) error {
	if err := dxvk.InstallLatest(g.InstallDir, g.Exe); err != nil {
		return err
	}
	if err := setDefaultWindowsLaunch(g); err != nil {
		return fmt.Errorf("DXVK 已安装，但设置默认启动参数失败：%w", err)
	}
	return nil
}

func ProcessLaunchOnly(game string) int {
	g, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	if err := setDefaultWindowsLaunch(g); err != nil {
		fmt.Fprintln(os.Stderr, "设置启动参数失败："+err.Error())
		return 1
	}
	fmt.Println("仅设置启动参数，未下载或安装 DXVK。")
	return 0
}

func setDefaultWindowsLaunch(g resolvedGame) error {
	base := strings.TrimSuffix(filepath.Base(g.Exe), filepath.Ext(g.Exe))
	shortcutName := base + "_D3D11.lnk"
	shortcutPath := filepath.Join(g.RootDir, shortcutName)
	manifest, err := dxvk.ReadManifest(g.InstallDir)
	if errors.Is(err, os.ErrNotExist) {
		manifest = dxvk.Manifest{Files: map[string]string{}}
	} else if err != nil {
		return err
	}
	if manifest.Shortcut != "" && (manifest.Shortcut != shortcutName || manifest.ShortcutDirectory(g.InstallDir) != g.RootDir) {
		if err := dxvk.RemoveManifestShortcut(g.InstallDir, manifest); err != nil {
			return err
		}
	}
	if err := shortcut.WriteWindowsShortcut(shortcutPath, g.Exe, g.InstallDir, g.Args); err != nil {
		return err
	}
	addedFullscreen, err := compat.DisableFullscreenOptimizations(g.Exe)
	if err != nil {
		return fmt.Errorf("禁用全屏优化失败：%w", err)
	}
	if addedFullscreen {
		manifest.DisableFullscreenOptimizations = true
	}
	hasFullscreen, err := compat.HasDisableFullscreenOptimizations(g.Exe)
	if err != nil {
		return fmt.Errorf("检查禁用全屏优化状态失败：%w", err)
	}
	manifest.Shortcut = shortcutName
	manifest.ShortcutDir = ""
	if g.RootDir != g.InstallDir {
		manifest.ShortcutDir = g.RootDir
	}
	manifest.LaunchArgs = g.Args
	if err := dxvk.WriteManifest(g.InstallDir, manifest); err != nil {
		return err
	}
	fmt.Printf("已设置默认 D3D11 启动参数：%s\n", strings.Join(g.Args, " "))
	fmt.Printf("已创建启动快捷方式：%s\n", shortcutPath)
	if hasFullscreen {
		fmt.Println("已启用禁用全屏优化（DISABLEDXMAXIMIZEDWINDOWEDMODE）。")
	} else {
		fmt.Println("未启用禁用全屏优化。")
	}
	if len(manifest.Files) > 0 {
		fmt.Println("之后通过该快捷方式打开游戏，默认使用 D3D11 + DXVK 链路。")
	} else {
		fmt.Println("之后通过该快捷方式打开游戏，默认使用 D3D11 启动参数（未安装 DXVK）。")
	}
	return nil
}

func CheckStatus(game string) int {
	g, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	dir, exe := g.InstallDir, g.Exe
	manifest, merr := dxvk.ReadManifest(dir)
	if merr == nil {
		if manifest.Version != "" {
			fmt.Printf("DXVK 记录：%s\n", manifest.Version)
		} else {
			fmt.Println("DXVK 记录：未安装（仅设置启动参数）")
		}
		for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
			path := filepath.Join(dir, name)
			got, err := fsutil.FileSHA256(path)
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
		if manifest.Shortcut != "" && shortcut.SafeShortcutName(manifest.Shortcut) {
			sp := filepath.Join(manifest.ShortcutDirectory(dir), manifest.Shortcut)
			if unity.IsFile(sp) {
				fmt.Printf("默认启动参数：%s（快捷方式：%s）\n", strings.Join(manifest.LaunchArgs, " "), sp)
			} else {
				fmt.Printf("默认启动快捷方式缺失：%s\n", sp)
			}
		} else {
			fmt.Println("默认启动参数：未设置")
		}
	} else if errors.Is(merr, os.ErrNotExist) {
		fmt.Println("DXVK 记录：未安装")
		for _, target := range dxvk.DefaultHashes {
			path := filepath.Join(dir, target.Name)
			got, err := fsutil.FileSHA256(path)
			if err != nil {
				fmt.Printf("  %s: 未安装\n", target.Name)
			} else if strings.EqualFold(got, target.Sum) {
				fmt.Printf("  %s: 已安装（DXVK 哈希匹配）\n", target.Name)
			} else {
				fmt.Printf("  %s: 已存在（SHA256：%s）\n", target.Name, got)
			}
		}
		fmt.Println("默认启动参数：未设置")
	} else {
		fmt.Println("读取 DXVK 记录失败：" + merr.Error())
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		if unity.IsFile(filepath.Join(dir, name+".unity-renderer.bak")) {
			fmt.Printf("备份：%s.unity-renderer.bak 存在\n", name)
		}
	}
	hasFullscreen, err := compat.HasDisableFullscreenOptimizations(exe)
	if err != nil {
		fmt.Println("禁用全屏优化：读取失败（" + err.Error() + "）")
	} else if hasFullscreen {
		fmt.Println("禁用全屏优化：已启用")
	} else {
		fmt.Println("禁用全屏优化：未启用")
	}
	return 0
}

func RestoreGame(game string) int {
	g, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	return restoreWindowsAt(g)
}

func restoreWindowsAt(g resolvedGame) int {
	dir, exe := g.InstallDir, g.Exe
	manifest, manifestErr := dxvk.ReadManifest(dir)
	if _, err := os.Stat(filepath.Join(dir, dxvk.ManifestFile)); errors.Is(err, os.ErrNotExist) {
		if err := dxvk.Cleanup(dir, dxvk.DefaultHashes); err != nil {
			fmt.Fprintln(os.Stderr, "恢复失败："+err.Error())
			return 1
		}
	}
	if err := dxvk.RestoreBackups(dir); err != nil {
		fmt.Fprintln(os.Stderr, "恢复失败："+err.Error())
		return 1
	}
	if manifestErr == nil && manifest.DisableFullscreenOptimizations {
		removed, err := compat.RemoveDisableFullscreenOptimizations(exe)
		if err != nil {
			fmt.Fprintln(os.Stderr, "恢复禁用全屏优化失败："+err.Error())
			return 1
		}
		if removed {
			fmt.Println("已移除禁用全屏优化。")
		}
	}
	fmt.Println("已还原 / 移除本工具的 Windows DXVK 与默认启动设置。")
	return 0
}

func windowsDXVKInfo() int {
	fmt.Println("DXVK→Vulkan 模式需要实际加载的 DXVK 日志证据（不是只看工具返回）。")
	fmt.Println("本工具不内嵌 DXVK；可选择主菜单 1 或 --action InstallDxvk 从 GitHub 下载并安装最新 DXVK。")
	return 0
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
	g, code, ok := resolveWindowsGame(game)
	if !ok {
		return code
	}
	switch action {
	case "Restore":
		return restoreWindowsAt(g)
	case "InstallDxvk":
		if err := setupDefaultWindowsChain(g); err != nil {
			fmt.Fprintln(os.Stderr, "设置失败："+err.Error())
			return 1
		}
		return 0
	case "SetLaunch":
		if err := setDefaultWindowsLaunch(g); err != nil {
			fmt.Fprintln(os.Stderr, "设置启动参数失败："+err.Error())
			return 1
		}
		fmt.Println("仅设置启动参数，未下载或安装 DXVK。")
		return 0
	case "Check":
		fmt.Println(g.Exe)
		return 0
	case "Dx11":
		fmt.Printf("Confirm native D3D11 setup for: %s\n", g.Exe)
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
		cmd := exec.Command(g.Exe, g.Args...)
		cmd.Dir = g.InstallDir
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "启动失败："+err.Error())
			return 1
		}
		fmt.Printf("已启动：%s %s\n", g.Exe, strings.Join(g.Args, " "))
		return 0
	default:
		return 2
	}
}
