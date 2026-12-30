# Unity Renderer Switcher

针对 Windows Unity / Unreal Engine 游戏的 D3D11 启动切换工具。**Linux 使用 Bottles**；Linux 模式只把指定游戏的启动参数设为 `-force-d3d11`，不关闭 DXVK、不改 Wine 前缀里的 DLL。所有平台逻辑均为 Go 实现，不再附带 bat / sh / PowerShell / Python 脚本。

## 构建

需要 Go 1.22 或更新版本（首次构建会通过 Go module 拉取 `gopkg.in/yaml.v3`）：

```bash
go build -o bin/unity-renderer-switcher ./cmd/unity-renderer-switcher
```

交叉编译 Windows 可执行文件：

```bash
GOOS=windows GOARCH=amd64 go build -o bin/UnityRenderer.exe ./cmd/unity-renderer-switcher
```

## Linux · Bottles

直接运行 `./unity-renderer-switcher` 会显示 `1/2/3/4` 交互菜单：

1. 为游戏安装 DXVK 并设置为 D3D11（Windows 默认链路，含禁用全屏优化）
2. 仅设置启动参数（Linux 走 Bottles；Windows 创建带 `-force-d3d11` 的启动快捷方式并禁用全屏优化，不安装 DXVK）
3. 查看当前状态
4. 还原 / 移除本工具设置

选项 `2` 会检查当前系统：Linux 进入 Bottles 的启动参数设置；Windows 只设置启动参数、创建 `-force-d3d11` 快捷方式并写入该 exe 的“禁用全屏优化”兼容性标记（`DISABLEDXMAXIMIZEDWINDOWEDMODE`），不下载或改动 DXVK DLL。Flatpak 用户要能在终端看到 Bottles 数据目录，或用 `--data-dir` 指定：

```bash
./unity-renderer-switcher
./unity-renderer-switcher "/games/你的游戏" --check
./unity-renderer-switcher "/games/你的游戏" --dxvk
```

`--dxvk` 的名称是历史用法（`--direct3d11` 等价）：它的实际行为是**强制游戏 D3D11，仍保留 DXVK**。需先在 Bottles 的 Programs 中有且只有一个匹配这个 exe 的程序项，程序会核对前缀中的 Windows 路径。写入的是该程序项的参数，不动 Bottle 的其他游戏或全局 DXVK 开关。`--check` 只显示当前参数，不修改配置。

改完**退出并重新打开 Bottles**，再从这个 Programs 条目启动。若 Bottles 把修改前的状态写回，请退出它再运行程序。恢复：

```bash
./unity-renderer-switcher "/games/你的游戏" --restore --bottle "你的Bottle名"
```

Flatpak 默认数据目录通常是 `~/.var/app/com.usebottles.bottles/data/bottles`，普通安装通常是 `~/.local/share/bottles`。程序会识别。原生 Linux Unity（ELF）不存在 Windows 的 D3D11 路径，程序会拒绝。

## Windows · 原生 D3D11

```text
UnityRenderer.exe 1 "D:\Games\某 Unity 游戏"
```

不传参数时会显示交互菜单。主菜单选项 `1`（以及 `UnityRenderer.exe 1 "D:\Games\某 Unity 游戏"`）会为游戏从 [doitsujin/dxvk](https://github.com/doitsujin/dxvk) 下载并安装 DXVK（`d3d11.dll` + `dxgi.dll`），同时设置 D3D11 启动参数 `-force-d3d11`，并在游戏目录创建带该参数的启动快捷方式 `*_D3D11.lnk`，同时给游戏 exe 启用“禁用全屏优化”；之后通过该快捷方式打开游戏，默认就是 D3D11 + DXVK 链路。建议先备份游戏副本；不要把 DXVK 的 `dxgi.dll` 当作兼容所有驱动的保证，也不要在反作弊游戏里装未经验证的替代 DLL。

Windows 辅助动作也可用参数调用：

```powershell
UnityRenderer.exe --game "D:\Games\某 Unity 游戏" --action Check
UnityRenderer.exe --game "D:\Games\某 Unity 游戏" --action InstallDxvk
UnityRenderer.exe --game "D:\Games\某 Unity 游戏" --action SetLaunch
UnityRenderer.exe --game "D:\Games\某 Unity 游戏" --action Launch
UnityRenderer.exe --game "D:\Games\某 Unity 游戏" --action Restore
```

`--action` 支持 `Check`、`Dx11`、`Dxvk`、`DxvkLog`、`Restore`、`Launch`、`InstallDxvk`、`SetLaunch`；`InstallDxvk` 会安装 DXVK、创建默认 D3D11+DXVK 启动快捷方式并启用“禁用全屏优化”，`SetLaunch` 只创建 `-force-d3d11` 启动快捷方式、启用“禁用全屏优化”而不改动 DXVK，`Launch` 直接以 `-force-d3d11` 启动游戏，`Check` 会显示禁用全屏优化状态，`Restore` 会移除本工具安装的 DXVK、快捷方式、记录以及本工具添加的禁用全屏优化标记，并把 `*.unity-renderer.bak` 备份还原为 `d3d11.dll` / `dxgi.dll`。非当前系统的模式可显式使用 `unity-renderer-switcher bottles ...` 或 `unity-renderer-switcher windows ...`。

### Unreal Engine 游戏

同一套 Windows 命令也识别打包后的 Unreal Engine 游戏：

- **入口解析**：包根目录需有 `Engine\`（含 `Binaries` / `Config` / `Content` 之一）和 `<Project>\Binaries\Win64\*-Win64-Shipping.exe`。传入目录、根目录的 bootstrap exe 或真正的 shipping exe 都会解析到 **shipping exe**；也兼容 `Binaries\Win64` 缺失、游戏 exe 直接放在根目录的布局。多个候选且无法区分时会拒绝。
- **D3D11 判定**：只认打包时 cook 进 `PCD3D_SM5` 着色器的游戏。检查散装的 `Engine\GlobalShaderCache-PCD3D_SM5.bin` / `Content\ShaderArchive-*-PCD3D_SM5-*.ushaderbytecode`，也会检查包根目录的 `Manifest_*.txt` 以及 `Content\Paks` 里的 `.utoc`（读取索引）和 `.pak`（读取末尾 8 MB 索引）。找不到任何 SM5 证据就判定**不支持 D3D11**，直接跳过、不创建快捷方式也不改任何文件；有证据才会设置参数。
- **启动参数**：`-d3d11`（Unreal 的 D3D11 RHI 开关，不是 Unity 的 `-force-d3d11`）。
- **目录**：DXVK 的 `d3d11.dll` / `dxgi.dll` 安装到 shipping exe 所在目录（即 `<Project>\Binaries\Win64`，DLL 搜索跟着真实 exe 走），启动快捷方式却是放在包根目录，`--action Launch` 也直接启动 shipping exe。安装记录里的 `shortcut_dir` 记录快捷方式目录，`Restore` 会一起清理。禁用全屏优化标记加在 shipping exe 上。
- **验证**：静态判定只说明打包时带了 DX11 着色器，实际是否切过去要看游戏日志里的 `LogD3D11RHI` / `Chosen D3D11 Adapter`；若启动报 `global shader cache ... missing` 或 `not configured to support it`，用 `Restore` 还原即可。

### 下载 DXVK / 回退

主菜单 `1`（完整安装 DXVK + 启动参数）或 `--action InstallDxvk` 会通过 GitHub API 获取 `doitsujin/dxvk` 最新正式版，优先校验发布资源提供的 SHA-256 摘要，按游戏 exe 的 PE 架构选择 `x64` / `x32` 目录中的 `d3d11.dll` 与 `dxgi.dll` 安装到游戏 exe 同目录。已有的原 DLL 会先备份为 `*.unity-renderer.bak`（不会把已有 DXVK 当原文件备份），安装记录写入 `.unity-renderer-dxvk.json`，同时记录快捷方式和 `-force-d3d11` 启动参数，供 `Restore` / 主菜单 `4` 清理回退。主菜单 `2`（Linux 走 Bottles）在 Windows 上以及 `--action SetLaunch` 只写入同一份启动快捷方式/参数记录，并启用禁用全屏优化，不下载或改动 DXVK DLL。下载与安装需要连接 GitHub；如网络不可用，仍可手动从官方 [DXVK releases](https://github.com/doitsujin/dxvk/releases) 下载并放入游戏副本目录。

主菜单 `4`、数字参数 `4` 以及 `--action Restore` 会移除本工具安装的 DXVK，并兼容以下 DXVK 3.2.1 x64 的 **SHA-256 匹配**旧文件；不匹配的文件不会删除：

- DXVK 3.2.1 x64 `d3d11.dll`：`6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a`
- DXVK 3.2.1 x64 `dxgi.dll`：`eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbb9ff6eac26e401`

如需对照 `D3D11 + DXVK → Vulkan`，可从官方 [DXVK releases](https://github.com/doitsujin/dxvk/releases) 获取包，将原始 DLL 放在**副本**的游戏 exe 同一目录，而且应同时保存原始文件来恢复。使用 `-force-d3d11`；`GoldenCatPrincess_d3d11.log` 的 `DXVK:` 行和 `Found device` 才证明它实际走 Vulkan，单看游戏引擎的 `Direct3D 11` 不够。

## 实现说明

所有逻辑都在 Go 中：Linux 使用 `gopkg.in/yaml.v3` 保留并修改 `bottle.yml` 的字段，同时记录可回退的 JSON 日志；Windows 的 Unity / Unreal 布局识别、PE 校验、SHA-256 清理、备份还原和全屏优化兼容性标记均为纯 Go，不依赖 PowerShell、Bash 或 Python。

## 项目结构

```text
cmd/unity-renderer-switcher/  程序入口与交互菜单
internal/bottles/             Linux / Bottles 配置修改
internal/cli/                 交互输入与用法文本
internal/compat/              Windows 全屏优化兼容性标记
internal/dxvk/                DXVK 下载、安装、校验与还原
internal/fsutil/              文件替换与 SHA-256 工具
internal/shortcut/            Windows 快捷方式（COM / 回退实现）
internal/testutil/            测试辅助
internal/unity/               Unity 目录与 PE 识别
internal/unreal/              Unreal Engine 布局识别与 D3D11 (PCD3D_SM5) 判定
internal/windows/             Windows 游戏检测与启动链路
bin/                          构建产物（已忽略）
```

> 备份完整的游戏副本和 Bottles 配置；不要在未备份的原版目录上直接尝试实验性 DLL。不要将此工具用于反作弊保护的安装；它不是反作弊绕过或稳定的跨引擎通用转换器。
