# Unity Renderer Switcher

针对 Windows Unity 游戏�?D3D11 启动切换工具�?*Linux 使用 Bottles**；Linux 模式只把指定游戏的启动参数设�?`-force-d3d11`，不关闭 DXVK、不�?Wine 前缀里的 DLL。所有平台逻辑均为 Go 实现，不再附�?bat / sh / PowerShell / Python 脚本�?

## 构建

需�?Go 1.22 或更新版本（首次构建会通过 Go module 拉取 `gopkg.in/yaml.v3`）：

```bash
go build -o bin/unity-renderer-switcher ./cmd/unity-renderer-switcher
```

交叉编译 Windows 可执行文件：

```bash
GOOS=windows GOARCH=amd64 go build -o bin/UnityRenderer.exe ./cmd/unity-renderer-switcher
```

## Linux · Bottles

直接运行 `./unity-renderer-switcher` 会显�?`1/2/3/4` 交互菜单�?

1. 为游戏安�?DXVK 并设置为 D3D11（Windows 默认链路�?
2. 仅设置启动参数（Linux �?Bottles；Windows 只创建带 `-force-d3d11` 的启动快捷方式，不安�?DXVK�?
3. 查看当前状�?
4. 还原 / 移除本工具设�?

选项 `2` 会检查当前系统：Linux 进入 Bottles 的启动参数设置；Windows 只设置启动参数，不下载或改动 DXVK DLL。Flatpak 用户要能在终端看�?Bottles 数据目录，或�?`--data-dir` 指定�?

```bash
./unity-renderer-switcher
./unity-renderer-switcher "/games/你的游戏" --check
./unity-renderer-switcher "/games/你的游戏" --dxvk
```

`--dxvk` 的名称是历史用法（`--direct3d11` 等价）：它的实际行为�?*强制游戏 D3D11，仍保留 DXVK**。需先在 Bottles �?Programs 中有且只有一个匹配这�?exe 的程序项，程序会核对前缀中的 Windows 路径。写入的是该程序项的参数，不�?Bottle 的其他游戏或全局 DXVK 开关。`--check` 只显示当前参数，不修改配置�?

改完**退出并重新打开 Bottles**，再从这�?Programs 条目启动。若 Bottles 把修改前的状态写回，请退出它再运行程序。恢复：

```bash
./unity-renderer-switcher "/games/你的游戏" --restore --bottle "你的Bottle�?
```

Flatpak 默认数据目录通常�?`~/.var/app/com.usebottles.bottles/data/bottles`，普通安装通常�?`~/.local/share/bottles`。程序会识别。原�?Linux Unity（ELF）不存在 Windows �?D3D11 路径，程序会拒绝�?

## Windows · 原生 D3D11

```text
UnityRenderer.exe 1 "D:\Games\�?Unity 游戏"
```

不传参数时会显示交互菜单。主菜单选项 `1`（以�?`UnityRenderer.exe 1 "D:\Games\�?Unity 游戏"`）会为游戏从 [doitsujin/dxvk](https://github.com/doitsujin/dxvk) 下载并安�?DXVK（`d3d11.dll` + `dxgi.dll`），同时设置 D3D11 启动参数 `-force-d3d11`，并在游戏目录创建带该参数的启动快捷方式 `*_D3D11.lnk`；之后通过该快捷方式打开游戏，默认就�?D3D11 + DXVK 链路。建议先备份游戏副本；不要把 DXVK �?`dxgi.dll` 当作兼容所有驱动的保证，也不要在反作弊游戏里装未经验证的替�?DLL�?

Windows 辅助动作也可用参数调用：

```powershell
UnityRenderer.exe --game "D:\Games\�?Unity 游戏" --action Check
UnityRenderer.exe --game "D:\Games\�?Unity 游戏" --action InstallDxvk
UnityRenderer.exe --game "D:\Games\�?Unity 游戏" --action SetLaunch
UnityRenderer.exe --game "D:\Games\�?Unity 游戏" --action Restore
```

`--action` 支持 `Check`、`Dx11`、`Dxvk`、`DxvkLog`、`Restore`、`Launch`、`InstallDxvk`、`SetLaunch`；`InstallDxvk` 会安�?DXVK 并创建默�?D3D11+DXVK 启动快捷方式，`SetLaunch` 只创�?`-force-d3d11` 启动快捷方式而不改动 DXVK，`Launch` 直接�?`-force-d3d11` 启动游戏，`Restore` 会移除本工具安装�?DXVK、快捷方式和记录，并�?`*.unity-renderer.bak` 备份还原�?`d3d11.dll` / `dxgi.dll`。非当前系统的模式可显式使用 `unity-renderer-switcher bottles ...` �?`unity-renderer-switcher windows ...`�?

### 下载 DXVK / 回退

主菜�?`1`（完整安�?DXVK + 启动参数）或 `--action InstallDxvk` 会通过 GitHub API 获取 `doitsujin/dxvk` 最新正式版，优先校验发布资源提供的 SHA-256 摘要，按游戏 exe �?PE 架构选择 `x64` / `x32` 目录中的 `d3d11.dll` �?`dxgi.dll` 安装到游�?exe 同目录。已有的�?DLL 会先备份�?`*.unity-renderer.bak`（不会把已有 DXVK 当原文件备份），安装记录写入 `.unity-renderer-dxvk.json`，同时记录快捷方式和 `-force-d3d11` 启动参数，供 `Restore` / 主菜�?`4` 清理回退。主菜单 `2`（Linux �?Bottles）在 Windows 上以�?`--action SetLaunch` 只写入同一份启动快捷方�?参数记录，不下载或改�?DXVK DLL。下载与安装需要连�?GitHub；如网络不可用，仍可手动从官�?[DXVK releases](https://github.com/doitsujin/dxvk/releases) 下载并放入游戏副本目录�?

主菜�?`4`、数字参�?`4` 以及 `--action Restore` 会移除本工具安装�?DXVK，并兼容以下 DXVK 3.2.1 x64 �?**SHA-256 匹配**旧文件；不匹配的文件不会删除�?

- DXVK 3.2.1 x64 `d3d11.dll`：`6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a`
- DXVK 3.2.1 x64 `dxgi.dll`：`eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbbb9ff6eac26e401`

如需对照 `D3D11 + DXVK �?Vulkan`，可从官�?[DXVK releases](https://github.com/doitsujin/dxvk/releases) 获取包，将原�?DLL 放在**副本**的游�?exe 同一目录，而且应同时保存原始文件来恢复。使�?`-force-d3d11`；`GoldenCatPrincess_d3d11.log` �?`DXVK:` 行和 `Found device` 才证明它实际�?Vulkan，单看游戏引擎的 `Direct3D 11` 不够�?

## 实现说明

所有逻辑都在 Go 中：Linux 使用 `gopkg.in/yaml.v3` 保留并修�?`bottle.yml` 的字段，同时记录可回退�?JSON 日志；Windows �?Unity 布局识别、PE 校验、SHA-256 清理和备份还原均为纯 Go，不依赖 PowerShell、Bash �?Python�?

> 备份完整的游戏副本和 Bottles 配置；不要在未备份的原版目录上直接尝试实验�?DLL。不要将此工具用于反作弊保护的安装；它不是反作弊绕过或稳定的跨引擎通用转换器�?

## ��Ŀ�ṹ

```text
cmd/unity-renderer-switcher/  ��������뽻���˵�
internal/bottles/             Linux / Bottles �����޸�
internal/dxvk/                DXVK ���ء���װ��У���뻹ԭ
internal/shortcut/            Windows ��ݷ�ʽ��COM / ����ʵ�֣�
internal/windows/             Windows ��Ϸ�����������·
internal/unity/               Unity Ŀ¼�� PE ʶ��
internal/cli/                 �����������÷��ı�
internal/fsutil/              �ļ�д�����ϣ����
internal/testutil/            ���Ը���
bin/                          ��������Ѻ��ԣ�
```
