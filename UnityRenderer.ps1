param(
  [Parameter(Mandatory=$true)][string]$Game,
  [Parameter(Mandatory=$true)][ValidateSet('Check','Dx11','Dxvk','DxvkLog','Restore','Launch')][string]$Action,
  [string]$LogPath = '',
  [int]$Seconds = 1
)
$ErrorActionPreference = 'Stop'
function Get-NativeExe([string]$p) {
  if (-not (Test-Path -LiteralPath $p)) { return @() }
  if ((Get-Item -LiteralPath $p).PSIsContainer) {
    $dir = Get-Item -LiteralPath $p
    return @(Get-ChildItem -LiteralPath $dir.FullName -Filter '*.exe' -File | Where-Object {
      if ($_.Name -match '^(UnityCrashHandler|UnityInstaller|Uninstall|UnityVulcan)') { return $false }
      $d = Join-Path $dir.FullName ($_.BaseName + '_Data')
      $hit = (Test-Path -LiteralPath "$d\globalgamemanagers") -and (Test-Path -LiteralPath "$d\ScriptingAssemblies.json") -and (Test-Path -LiteralPath "$d\boot.config") -and (Get-ChildItem -LiteralPath "$d\Managed" -Filter 'UnityEngine*.dll' -File -ErrorAction SilentlyContinue) -and (Test-Path -LiteralPath (Join-Path $dir.FullName 'UnityPlayer.dll'))
      [bool]$hit
    })
  }
  $file = Get-Item -LiteralPath $p
  if ($file.Extension -ne '.exe') { return @() }
  $dir = $file.DirectoryName
  $d = Join-Path $dir ($file.BaseName + '_Data')
  if ((Test-Path -LiteralPath "$d\globalgamemanagers") -and (Test-Path -LiteralPath "$d\ScriptingAssemblies.json") -and (Test-Path -LiteralPath "$d\boot.config") -and (Get-ChildItem -LiteralPath "$d\Managed" -Filter 'UnityEngine*.dll' -File -ErrorAction SilentlyContinue) -and (Test-Path -LiteralPath (Join-Path $dir 'UnityPlayer.dll'))) { return @($file) }
  return @()
}
$cands = @(Get-NativeExe $Game)
if ($cands.Count -ne 1) { Write-Host "Found $($cands.Count) recognizable standard Unity entry exe(s). Give a directory with one game or specify its exe."; exit 3 }
$exe = $cands[0].FullName; $dir = $cands[0].DirectoryName
if ($Action -eq 'Restore') {
  foreach ($n in 'd3d11.dll','dxgi.dll') {
    $bak = Join-Path $dir ($n + '.unity-renderer.bak'); $cur = Join-Path $dir $n
    if (Test-Path -LiteralPath $bak) { Move-Item -LiteralPath $bak -Destination $cur -Force; Write-Host "Restored $n from this tool's backup." }
  }
  exit 0
}
if ($Action -eq 'Check') { Write-Host $exe; exit 0 }
if ($Action -eq 'Dx11') {
  Write-Host "Confirm native D3D11 setup for: $exe"
  exit 0
}
if (-not $LogPath) { $defaultLogs = Join-Path ([Environment]::GetFolderPath('MyDocuments')) 'Unity\Company\Product'; $LogPath = $defaultLogs; Write-Host 'LogPath not supplied. Use -LogPath for actual DXVK log.' }
exit 0
