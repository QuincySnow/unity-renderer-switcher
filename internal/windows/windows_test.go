package windows

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"unity-renderer-switcher/internal/compat"
	"unity-renderer-switcher/internal/dxvk"
	"unity-renderer-switcher/internal/testutil"
)

func TestWindowsRestoreAndCheck(t *testing.T) {
	dir := t.TempDir()
	exe := testutil.MakeUnityGame(t, dir, "Demo")
	if code := runWindowsAction(dir, "Check", "", 1); code != 0 {
		t.Fatalf("Check exit %d", code)
	}
	bak := filepath.Join(dir, "d3d11.dll.unity-renderer.bak")
	cur := filepath.Join(dir, "d3d11.dll")
	if err := os.WriteFile(bak, []byte("backup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cur, []byte("current"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runWindowsAction(exe, "Restore", "", 1); code != 0 {
		t.Fatalf("Restore exit %d", code)
	}
	data, err := os.ReadFile(cur)
	if err != nil || string(data) != "backup" {
		t.Fatalf("restore content = %q, err=%v", data, err)
	}
	if _, err := os.Stat(bak); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup still exists: %v", err)
	}
}

func TestSetDefaultWindowsLaunchAndRestore(t *testing.T) {
	dir := t.TempDir()
	exe := testutil.MakeUnityGame(t, dir, "Game")
	if runtime.GOOS == "windows" {
		t.Cleanup(func() { _, _ = compat.RemoveDisableFullscreenOptimizations(exe) })
	}
	d3d11 := testutil.PeStub(0x8664)
	dxgi := testutil.PeStub(0x8664)
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), d3d11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dxgi.dll"), dxgi, 0o644); err != nil {
		t.Fatal(err)
	}
	sum11 := sha256.Sum256(d3d11)
	sumDXGI := sha256.Sum256(dxgi)
	if err := dxvk.WriteManifest(dir, dxvk.Manifest{
		Version: "v9.9.9",
		Files: map[string]string{
			"d3d11.dll": hex.EncodeToString(sum11[:]),
			"dxgi.dll":  hex.EncodeToString(sumDXGI[:]),
		},
	}); err != nil {
		t.Fatal(err)
	}
	g := resolvedGame{Engine: "Unity", Exe: exe, InstallDir: dir, RootDir: dir, Args: []string{flagD3D11}}
	if err := setDefaultWindowsLaunch(g); err != nil {
		t.Fatal(err)
	}
	manifest, err := dxvk.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Shortcut != "Game_D3D11.lnk" || len(manifest.LaunchArgs) != 1 || manifest.LaunchArgs[0] != flagD3D11 {
		t.Fatalf("manifest launch data = %#v", manifest)
	}
	shortcut := filepath.Join(dir, manifest.Shortcut)
	if _, err := os.Stat(shortcut); err != nil {
		t.Fatalf("shortcut missing: %v", err)
	}
	if runtime.GOOS == "windows" {
		has, err := compat.HasDisableFullscreenOptimizations(exe)
		if err != nil || !has {
			t.Fatalf("fullscreen optimizations flag not set: has=%v err=%v", has, err)
		}
	}
	if code := restoreWindowsAt(g); code != 0 {
		t.Fatalf("restoreWindowsAt exit %d", code)
	}
	for _, path := range []string{shortcut, filepath.Join(dir, "d3d11.dll"), filepath.Join(dir, "dxgi.dll"), filepath.Join(dir, dxvk.ManifestFile)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", path, err)
		}
	}
	if runtime.GOOS == "windows" {
		has, err := compat.HasDisableFullscreenOptimizations(exe)
		if err != nil || has {
			t.Fatalf("fullscreen optimizations flag not removed: has=%v err=%v", has, err)
		}
	}
}

func TestLaunchOnlySetup(t *testing.T) {
	dir := t.TempDir()
	exe := testutil.MakeUnityGame(t, dir, "Game")
	if runtime.GOOS == "windows" {
		t.Cleanup(func() { _, _ = compat.RemoveDisableFullscreenOptimizations(exe) })
	}
	if code := ProcessLaunchOnly(dir); code != 0 {
		t.Fatalf("ProcessLaunchOnly exit %d", code)
	}
	manifest, err := dxvk.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Version != "" || len(manifest.Files) != 0 {
		t.Fatalf("launch-only setup touched DXVK: %#v", manifest)
	}
	if manifest.Shortcut != "Game_D3D11.lnk" || len(manifest.LaunchArgs) != 1 || manifest.LaunchArgs[0] != flagD3D11 {
		t.Fatalf("launch-only manifest = %#v", manifest)
	}
	shortcut := filepath.Join(dir, manifest.Shortcut)
	if _, err := os.Stat(shortcut); err != nil {
		t.Fatalf("shortcut missing: %v", err)
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("launch-only setup installed %s", name)
		}
	}
	if runtime.GOOS == "windows" {
		has, err := compat.HasDisableFullscreenOptimizations(exe)
		if err != nil || !has {
			t.Fatalf("fullscreen optimizations flag not set: has=%v err=%v", has, err)
		}
	}
	g := resolvedGame{Engine: "Unity", Exe: exe, InstallDir: dir, RootDir: dir, Args: []string{flagD3D11}}
	if code := restoreWindowsAt(g); code != 0 {
		t.Fatalf("restoreWindowsAt exit %d", code)
	}
	for _, path := range []string{shortcut, filepath.Join(dir, dxvk.ManifestFile)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", path, err)
		}
	}
	if runtime.GOOS == "windows" {
		has, err := compat.HasDisableFullscreenOptimizations(exe)
		if err != nil || has {
			t.Fatalf("fullscreen optimizations flag not removed: has=%v err=%v", has, err)
		}
	}
}

func TestResolveWindowsGameRejectsARM64(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "Game_Data", "Managed")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"globalgamemanagers", "ScriptingAssemblies.json", "boot.config"} {
		if err := os.WriteFile(filepath.Join(dir, "Game_Data", name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "UnityEngine.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "UnityPlayer.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Game.exe"), testutil.PeStub(0xAA64), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, code, ok := resolveWindowsGame(dir); ok || code != 3 {
		t.Fatalf("ARM64 accepted: ok=%v code=%d", ok, code)
	}
}

// makeUnrealGame builds a packaged UE layout with the real game exe under
// <Project>\Binaries\Win64 and a root bootstrap exe. SM5 evidence is added when withSM5 is true.
func makeUnrealGame(t *testing.T, dir, project string, withSM5 bool) (bootstrap, shipping string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, "Engine", "Config", "BaseEngine.ini"), []byte(""))
	writeTestFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM6.bin"), []byte("sm6"))
	shipping = filepath.Join(dir, project, "Binaries", "Win64", project+"-Win64-Shipping.exe")
	if err := os.MkdirAll(filepath.Dir(shipping), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteTestExe(t, shipping, 0x8664)
	bootstrap = filepath.Join(dir, "Bootstrap.exe")
	writeTestFile(t, bootstrap, testutil.PeStub(0x8664))
	if withSM5 {
		writeTestFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM5.bin"), []byte("sm5"))
		writeTestFile(t, filepath.Join(dir, project, "Content", "ShaderArchive-"+project+"-PCD3D_SM5-PCD3D_SM5.ushaderbytecode"), []byte("sm5"))
	}
	return bootstrap, shipping
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveUnrealGame(t *testing.T) {
	dir := t.TempDir()
	bootstrap, shipping := makeUnrealGame(t, dir, "MyGame", true)
	win64 := filepath.Dir(shipping)
	for _, input := range []string{dir, bootstrap, shipping} {
		g, code, ok := resolveWindowsGame(input)
		if !ok || code != 0 {
			t.Fatalf("resolve(%q) failed: code=%d ok=%v", input, code, ok)
		}
		if g.Engine != "Unreal" || g.Exe != shipping || g.InstallDir != win64 || g.RootDir != dir {
			t.Fatalf("resolve(%q) = %+v", input, g)
		}
		if len(g.Args) != 1 || g.Args[0] != "-d3d11" {
			t.Fatalf("resolve(%q) args = %v, want [-d3d11]", input, g.Args)
		}
	}
}

func TestUnrealWithoutSM5IsSkipped(t *testing.T) {
	dir := t.TempDir()
	_, shipping := makeUnrealGame(t, dir, "MyGame", false)
	if _, code, ok := resolveWindowsGame(dir); ok || code != 0 {
		t.Fatalf("SM6-only UE accepted: ok=%v code=%d", ok, code)
	}
	if code := ProcessLaunchOnly(dir); code != 0 {
		t.Fatalf("ProcessLaunchOnly exit %d", code)
	}
	win64 := filepath.Dir(shipping)
	for _, path := range []string{
		filepath.Join(win64, dxvk.ManifestFile),
		filepath.Join(dir, "MyGame-Win64-Shipping_D3D11.lnk"),
	} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("SM6-only UE was modified: %s exists", path)
		}
	}
}

func TestUnrealLaunchOnlyAndRestore(t *testing.T) {
	dir := t.TempDir()
	_, shipping := makeUnrealGame(t, dir, "MyGame", true)
	win64 := filepath.Dir(shipping)
	if runtime.GOOS == "windows" {
		t.Cleanup(func() { _, _ = compat.RemoveDisableFullscreenOptimizations(shipping) })
	}
	if code := ProcessLaunchOnly(dir); code != 0 {
		t.Fatalf("ProcessLaunchOnly exit %d", code)
	}
	manifest, err := dxvk.ReadManifest(win64)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Shortcut != "MyGame-Win64-Shipping_D3D11.lnk" || manifest.ShortcutDir != dir {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.LaunchArgs) != 1 || manifest.LaunchArgs[0] != "-d3d11" {
		t.Fatalf("launch args = %v", manifest.LaunchArgs)
	}
	shortcut := filepath.Join(dir, manifest.Shortcut)
	if _, err := os.Stat(shortcut); err != nil {
		t.Fatalf("shortcut missing in root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(win64, manifest.Shortcut)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shortcut wrongly created next to shipping exe: %v", err)
	}
	if code := runWindowsAction(dir, "Restore", "", 1); code != 0 {
		t.Fatalf("Restore exit %d", code)
	}
	for _, path := range []string{shortcut, filepath.Join(win64, dxvk.ManifestFile)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", path, err)
		}
	}
}
