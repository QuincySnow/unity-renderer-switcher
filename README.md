# Unity Renderer Switcher

针对 Windows Unity 游戏的 D3D11 启动切换工具。**Linux 使用 Bottles**；Linux 脚本只把指定游戏的启动参数设为 `-force-d3d11`，不关闭 DXVK、不改 Wine 前缀里的 DLL。

## Linux · Bottles

需要可运行 `python3`、`PyYAML`。Flatpak 用户要能在终端看到 Bottles 数据目录，或用 `--data-dir` 指定：

```bash
bash UnityRenderer.sh "/games/你的游戏" --check
bash UnityRenderer.sh "/games/你的游戏" --dxvk
```

`--dxvk` 的名称是历史用法：它的实际行为是**强制游戏 D3D11，仍保留 DXVK**。需先在 Bottles 的 Programs 中有且只有一个匹配这个 exe 的程序项，脚本会核对前缀中的 Windows 路径。写入的是该程序项的参数，不动 Bottle 的其他游戏或全局 DXVK 开关。

改完**退出并重新打开 Bottles**，再从这个 Programs 条目启动。若 Bottles 把修改前的状态写回，请退出它再运行脚本。恢复：

```bash
bash UnityRenderer.sh "/games/你的游戏" --restore --bottle "你的Bottle名"
```

Flatpak 默认数据目录通常是 `~/.var/app/com.usebottles.bottles/data/bottles`，普通安装通常是 `~/.local/share/bottles`。脚本会识别。原生 Linux Unity（ELF）不存在 Windows 的 D3D11 路径，脚本会拒绝。

## Windows · Batch

```bat
UnityRenderer.bat 1 "D:\Games\某 Unity 游戏"
```

Windows 菜单只做**原生 D3D11**相关操作：识别标准的 `*.exe` + `*_Data` Unity 布局，并可核验、移除本脚本旧版本安装的指定 DXVK 文件；不会把 D3D12 的渲染调用自动改写为 D3D11。请用 `-force-d3d11` 启动。不要把 DXVK 的 `dxgi.dll` 当作兼容所有驱动的保证，也不要在反作弊游戏里装未经验证的替代 DLL。

### 旧工具留下的 DXVK / 回退

此工具当前不自动安装 DXVK。若先前的测试副本里已经留下以下两个 **SHA-256 匹配**的 DLL，选项 `1`/`3` 可移除它们；不匹配的文件不会删除：

- DXVK 3.2.1 x64 `d3d11.dll`：`6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a`
- DXVK 3.2.1 x64 `dxgi.dll`：`eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbbb9ff6eac26e401`

如需对照 `D3D11 + DXVK → Vulkan`，可从官方 [DXVK 3.2.1](https://github.com/doitsujin/dxvk/releases/tag/v3.2.1) 获取 Windows x64 包，将原始 DLL 放在**副本**的游戏 exe 同一目录，而且应同时保存原始文件来恢复。使用 `-force-d3d11`；`GoldenCatPrincess_d3d11.log` 的 `DXVK:` 行和 `Found device` 才证明它实际走 Vulkan，单看游戏引擎的 `Direct3D 11` 不够。

## 为什么桌面端用 PowerShell 辅助

Windows `cmd.exe` 对带空格、括号、中文的路径和显示编码处理不一致。`UnityRenderer.ps1` 为可选的 Windows 发现辅助脚本，由 PowerShell 执行；Batch 是 Windows 主入口。Linux 则用 Bash 调 Python 配置 Bottles 程序项。

> 备份完整的游戏副本和 Bottles 配置；不要在未备份的原版目录上直接尝试实验性 DLL。不要将此工具用于反作弊保护的安装；它不是反作弊绕过或稳定的跨引擎通用转换器。
