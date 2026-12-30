package unity

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"unity-renderer-switcher/internal/testutil"
)

func TestCheckWindowsPE(t *testing.T) {
	dir := t.TempDir()
	exe := testutil.MakeUnityGame(t, dir, "Demo")
	if err := CheckWindowsPE(exe); err != nil {
		t.Fatalf("valid PE rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.exe"), []byte("not a PE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckWindowsPE(filepath.Join(dir, "bad.exe")); !errors.Is(err, ErrNotPE) {
		t.Fatalf("bad PE error = %v", err)
	}
}

func TestFindNativeExes(t *testing.T) {
	dir := t.TempDir()
	exe := testutil.MakeUnityGame(t, dir, "Demo")
	if err := os.WriteFile(filepath.Join(dir, "UnityCrashHandler64.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("FindNativeExes = %v, want [%s]", got, exe)
	}
	if got := FindNativeExes(exe); len(got) != 1 || got[0] != exe {
		t.Fatalf("explicit exe = %v", got)
	}
}

func TestFindNativeExesIL2CPP(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "Game_Data")
	if err := os.MkdirAll(filepath.Join(data, "il2cpp_data"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"globalgamemanagers", "ScriptingAssemblies.json", "boot.config"} {
		if err := os.WriteFile(filepath.Join(data, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"UnityPlayer.dll", "GameAssembly.dll"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(dir, "Game.exe")
	if err := os.WriteFile(exe, testutil.PeStub(0x8664), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("FindNativeExes IL2CPP = %v, want [%s]", got, exe)
	}
}

// Single-archive builds ship data.unity3d instead of a loose globalgamemanagers file.
func TestFindNativeExesSingleArchive(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "Game_Data")
	if err := os.MkdirAll(filepath.Join(dir, "Game_Data", "Managed"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data.unity3d", "ScriptingAssemblies.json", "boot.config"} {
		if err := os.WriteFile(filepath.Join(data, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "Managed", "UnityEngine.CoreModule.dll"), []byte("Unity"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "UnityPlayer.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "Game.exe")
	if err := os.WriteFile(exe, testutil.PeStub(0x8664), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("FindNativeExes single archive = %v, want [%s]", got, exe)
	}
	if got := FindNativeExes(exe); len(got) != 1 || got[0] != exe {
		t.Fatalf("explicit exe = %v, want [%s]", got, exe)
	}
}

// Older Unity builds have no ScriptingAssemblies.json (and sometimes no boot.config).
func TestFindNativeExesWithoutScriptingAssemblies(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "OldGame_Data")
	if err := os.MkdirAll(filepath.Join(data, "Managed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "globalgamemanagers"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "Managed", "UnityEngine.dll"), []byte("Unity"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "UnityPlayer.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "OldGame.exe")
	if err := os.WriteFile(exe, testutil.PeStub(0x8664), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("FindNativeExes older Unity = %v, want [%s]", got, exe)
	}
}

func TestFindNativeExesRejectsNoUnityData(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "Game_Data")
	if err := os.MkdirAll(filepath.Join(data, "Managed"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ScriptingAssemblies.json", "boot.config"} {
		if err := os.WriteFile(filepath.Join(data, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "Managed", "UnityEngine.dll"), []byte("Unity"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"UnityPlayer.dll", "Game.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := FindNativeExes(dir); len(got) != 0 {
		t.Fatalf("FindNativeExes without Unity data = %v, want none", got)
	}
}
