package unreal

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// makeUE creates a packaged Unreal layout: Engine\, <Project>\Binaries\Win64\<Project>-Win64-Shipping.exe
// and a root bootstrap exe. shaders are the file names to place under the project's Content folder.
func makeUE(t *testing.T, dir, project string, shaders ...string) (bootstrap, shipping string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "Engine", "Config", "BaseEngine.ini"), "")
	shipping = filepath.Join(dir, project, "Binaries", "Win64", project+"-Win64-Shipping.exe")
	writeFile(t, shipping, "MZ")
	bootstrap = filepath.Join(dir, "Game.exe")
	writeFile(t, bootstrap, "MZ")
	for _, name := range shaders {
		writeFile(t, filepath.Join(dir, project, "Content", name), "x")
	}
	return bootstrap, shipping
}

func TestDetectStandardLayout(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM5.bin"), "x")
	writeFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM6.bin"), "x")
	bootstrap, shipping := makeUE(t, dir, "MyGame",
		"ShaderArchive-MyGame-PCD3D_SM5-PCD3D_SM5.ushaderbytecode",
		"ShaderArchive-MyGame-PCD3D_SM6-PCD3D_SM6.ushaderbytecode")

	for _, input := range []string{dir, bootstrap, shipping} {
		got, ok := Detect(input)
		if !ok {
			t.Fatalf("Detect(%q) not recognized", input)
		}
		if got.Exe != shipping {
			t.Fatalf("Detect(%q).Exe = %q, want shipping exe %q", input, got.Exe, shipping)
		}
		if got.RootDir != dir || got.InstallDir != filepath.Dir(shipping) {
			t.Fatalf("Detect(%q) dirs = root %q install %q", input, got.RootDir, got.InstallDir)
		}
		if !got.SupportsD3D11 || len(got.Args) != 1 || got.Args[0] != D3D11Arg {
			t.Fatalf("Detect(%q) D3D11 = %v args %v", input, got.SupportsD3D11, got.Args)
		}
	}
}

func TestDetectSM6OnlyIsUnsupported(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM6.bin"), "x")
	writeFile(t, filepath.Join(dir, "Manifest_UFSFiles_Win64.txt"),
		"Engine/GlobalShaderCache-PCD3D_SM6.bin\t2026-12-14T08:09:39.490Z\n")
	writeFile(t, filepath.Join(dir, "MyGame", "Content", "Paks", "MyGame-Windows.utoc"),
		"ShaderArchive-MyGame-PCD3D_SM6-PCD3D_SM6.ushaderbytecode")
	_, shipping := makeUE(t, dir, "MyGame", "ShaderArchive-MyGame-PCD3D_SM6-PCD3D_SM6.ushaderbytecode")

	got, ok := Detect(dir)
	if !ok {
		t.Fatal("SM6-only UE game not recognized")
	}
	if got.SupportsD3D11 || len(got.Args) != 0 {
		t.Fatalf("SM6-only game marked D3D11: supported=%v args=%v", got.SupportsD3D11, got.Args)
	}
	if got.Exe != shipping {
		t.Fatalf("Exe = %q, want %q", got.Exe, shipping)
	}
}

func TestDetectSM5ArchiveWithoutEngineCache(t *testing.T) {
	dir := t.TempDir()
	makeUE(t, dir, "MyGame", "ShaderArchive-MyGame-PCD3D_SM5-PCD3D_SM5.ushaderbytecode")
	got, ok := Detect(dir)
	if !ok || !got.SupportsD3D11 {
		t.Fatalf("project SM5 archive not accepted: ok=%v info=%+v", ok, got)
	}
}

func TestDetectSM5InPackagedManifest(t *testing.T) {
	dir := t.TempDir()
	makeUE(t, dir, "MyGame")
	manifest := filepath.Join(dir, "Manifest_UFSFiles_Win64.txt")
	writeFile(t, manifest, "Engine/GlobalShaderCache-PCD3D_SM5.bin\t2026-12-14T08:09:40.192Z\n"+
		"Engine/GlobalShaderCache-PCD3D_SM6.bin\t2026-12-14T08:09:39.490Z\n")
	got, ok := Detect(dir)
	if !ok || !got.SupportsD3D11 {
		t.Fatalf("SM5 entry in packaged manifest not accepted: ok=%v info=%+v", ok, got)
	}
	if got.SM5Evidence != manifest {
		t.Fatalf("evidence = %q, want manifest %q", got.SM5Evidence, manifest)
	}
}

func TestDetectSM5InIoStoreIndex(t *testing.T) {
	dir := t.TempDir()
	makeUE(t, dir, "MyGame")
	utoc := filepath.Join(dir, "MyGame", "Content", "Paks", "MyGame-Windows.utoc")
	writeFile(t, utoc, "\x00\x01junk/../../MyGame/Content/ShaderArchive-MyGame-PCD3D_SM5-PCD3D_SM5.ushaderbytecode\x00")
	got, ok := Detect(dir)
	if !ok || !got.SupportsD3D11 {
		t.Fatalf("SM5 name in utoc not accepted: ok=%v info=%+v", ok, got)
	}
	if got.SM5Evidence != utoc {
		t.Fatalf("evidence = %q, want utoc %q", got.SM5Evidence, utoc)
	}
}

func TestDetectRootLevelExe(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Engine", "Config", "BaseEngine.ini"), "")
	writeFile(t, filepath.Join(dir, "Engine", "GlobalShaderCache-PCD3D_SM5.bin"), "x")
	writeFile(t, filepath.Join(dir, "MyGame", "Content", "placeholder.txt"), "")
	exe := filepath.Join(dir, "MyGame.exe")
	writeFile(t, exe, "MZ")

	got, ok := Detect(dir)
	if !ok {
		t.Fatal("root-level UE exe not recognized")
	}
	if got.Exe != exe || got.InstallDir != dir || got.RootDir != dir {
		t.Fatalf("root-level layout = %+v", got)
	}
}

func TestDetectRejectsNonUnreal(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Game.exe"), "MZ")
	writeFile(t, filepath.Join(dir, "Game_Data", "globalgamemanagers"), "{}")
	if got, ok := Detect(dir); ok {
		t.Fatalf("non-Unreal directory recognized: %+v", got)
	}
}
