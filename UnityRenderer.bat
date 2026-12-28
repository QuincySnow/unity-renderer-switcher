@echo off
setlocal EnableExtensions
chcp 65001 >nul
title Unity D3D11 launcher
rem Windows-only. This utility selects native D3D11; it does not add DXVK overload.
set "ROOT=%~dp0"
set "ARG=%~1"
set "GAME=%~2"
if defined GAME goto resolve
if /i "%ARG%"=="1" goto askpath
if /i "%ARG%"=="2" goto dxvk
if /i "%ARG%"=="3" goto askpath
echo 1. 原生 D3D11（移除本工具管理的 DXVK DLL）
echo 2. 仅查看 DXVK→Vulkan 说明
echo 3. 还原本工具备份
set "ARG="
set /p "ARG=选择 1-3 [默认 1]: "
if not defined ARG set "ARG=1"
:askpath
set "GAME="
if exist "%ROOT%GCP_dlsite_trial_v011025\GoldenCatPrincess.exe" set "GAME=%ROOT%GCP_dlsite_trial_v011025"
if not defined GAME if exist "%ROOT%..\GoldenCatPrincess_Data\" set "GAME=%ROOT%.."
if not defined GAME set /p "GAME=输入游戏目录或 exe 路径: "
:resolve
if not defined GAME goto noarg
set "GAME=%GAME:"=%"
if exist "%GAME%\" goto isfolder
if exist "%GAME%" goto isexe
echo 路径不存在：%GAME%
goto done
:isfolder
for %%I in ("%GAME%") do set "GAME=%%~fI"
if "%GAME:~-1%"=="\" set "GAME=%GAME:~0,-1%"
goto byname
:isexe
for %%I in ("%GAME%") do set "GAME=%%~dpI"
set "GAME=%GAME:~0,-1%"
goto byname
:byname
if /i "%ARG%"=="2" goto dxvk
if not exist "%GAME%\UnityPlayer.dll" goto noarg
if not exist "%GAME%\GoldenCatPrincess.exe" goto generic
if exist "%GAME%\GoldenCatPrincess_Data\boot.config" if exist "%GAME%\GoldenCatPrincess_Data\Managed\UnityEngine*.dll" goto discovered
if exist "%GAME%\GoldenCatPrincess_Data\ScriptingAssemblies.json" if exist "%GAME%\GoldenCatPrincess_Data\globalgamemanagers" goto discovered
goto generic
:discovered
set "EXE=GoldenCatPrincess.exe"
echo 已识别 Unity：%GAME%\GoldenCatPrincess.exe
goto run
:generic
echo 这是通用 bat 入口：该项目暂不会自动识别任意 Unity exe。
echo 已检查常见入口名；请在游戏目录确认后用 -force-d3d11 启动。没有修改文件。
goto done
:run
powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "$g=$env:GAME; $hashes=@{'d3d11.dll'='6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a';'dxgi.dll'='eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbbb9ff6eac26e401'}; foreach($n in $hashes.Keys){$p=Join-Path $g $n;if(!(Test-Path -LiteralPath $p)){continue};$mode=[IO.File]::ReadAllText((Join-Path $g $n+'.sha256'));$hash=(Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash.ToLower();if($hash -ne $hashes[$n]){Write-Host ('未移除已有 '+$n+'（SHA256 不匹配：'+$hash+'）');continue};Remove-Item -LiteralPath $p -Force;Write-Host ('已移除 '+$n+' (DXVK)')};Write-Host '请用 -force-d3d11 启动；未修改存档和系统 DLL。'"
if errorlevel 1 echo PowerShell 返回错误；未执行其他文件操作。
goto done
:dxvk
echo DXVK→Vulkan 模式需要实际加载的 DXVK 日志证据（不是只看 bat 返回）。
echo 本 bat 不打包 DXVK，也不在此修改 dx12/dx11 默认；Windows 可手动安装 DXVK 3.2.1。
goto done
:noarg
echo 未找到提供的路径或标准 Unity 项目入口，未改动。
exit /b 3
:done
if not "%NO_PAUSE%"=="1" pause
exit /b 0