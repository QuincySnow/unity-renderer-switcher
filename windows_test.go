package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckWindowsPE(t *testing.T) {
	dir := t.TempDir()
	exe := makeUnityGame(t, dir, "Demo")
	if err := checkWindowsPE(exe); err != nil {
		t.Fatalf("valid PE rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.exe"), []byte("not a PE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkWindowsPE(filepath.Join(dir, "bad.exe")); !errors.Is(err, errNotPE) {
		t.Fatalf("bad PE error = %v", err)
	}
}

func TestFindNativeExes(t *testing.T) {
	dir := t.TempDir()
	exe := makeUnityGame(t, dir, "Demo")
	if err := os.WriteFile(filepath.Join(dir, "UnityCrashHandler64.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := findNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("findNativeExes = %v, want [%s]", got, exe)
	}
	if got := findNativeExes(exe); len(got) != 1 || got[0] != exe {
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
	if err := os.WriteFile(exe, peStub(0x8664), 0o644); err != nil {
		t.Fatal(err)
	}
	got := findNativeExes(dir)
	if len(got) != 1 || got[0] != exe {
		t.Fatalf("findNativeExes IL2CPP = %v, want [%s]", got, exe)
	}
}

func TestCleanupDXVKOnlyRemovesMatchingHash(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("matching dll")
	sum := sha256.Sum256(payload)
	targets := []dllHash{
		{name: "d3d11.dll", sum: hex.EncodeToString(sum[:])},
		{name: "dxgi.dll", sum: "0000"},
	}
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dxgi.dll"), []byte("different"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cleanupDXVK(dir, targets); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "d3d11.dll")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("matching DLL still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dxgi.dll")); err != nil {
		t.Fatalf("mismatched DLL was removed: %v", err)
	}
}

func TestWindowsRestoreAndCheck(t *testing.T) {
	dir := t.TempDir()
	exe := makeUnityGame(t, dir, "Demo")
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
