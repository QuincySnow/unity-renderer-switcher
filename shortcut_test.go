package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteWindowsShortcut(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Game.exe")
	if err := os.WriteFile(target, peStub(0x8664), 0o644); err != nil {
		t.Fatal(err)
	}
	shortcut := filepath.Join(dir, "Game_D3D11_DXVK.lnk")
	if err := writeWindowsShortcut(shortcut, target, dir, []string{"-force-d3d11"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(shortcut)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 76 {
		t.Fatalf("shortcut too short: %d", len(data))
	}
	if got := binary.LittleEndian.Uint32(data[0:4]); got != 0x4C {
		t.Fatalf("HeaderSize = %#x", got)
	}
	clsid := []byte{
		0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
	}
	if !bytes.Equal(data[4:20], clsid) {
		t.Fatalf("CLSID mismatch: %x", data[4:20])
	}
	for _, want := range []string{target, "-force-d3d11", "Game.exe"} {
		encoded := utf16z(want)
		encoded = encoded[:len(encoded)-2]
		if !bytes.Contains(data, encoded) {
			t.Fatalf("shortcut missing UTF-16 string %q", want)
		}
	}
	if header := binary.LittleEndian.Uint32(data[76+4:]); header != 0x24 {
		t.Fatalf("LinkInfoHeaderSize = %#x", header)
	}
	if size := binary.LittleEndian.Uint32(data[76:]); int(size) <= 0x24 || 76+int(size) > len(data) {
		t.Fatalf("LinkInfoSize = %#x", size)
	}
}

func TestSetDefaultWindowsLaunchAndRestore(t *testing.T) {
	dir := t.TempDir()
	exe := makeUnityGame(t, dir, "Game")
	d3d11 := peStub(0x8664)
	dxgi := peStub(0x8664)
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), d3d11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dxgi.dll"), dxgi, 0o644); err != nil {
		t.Fatal(err)
	}
	sum11 := sha256.Sum256(d3d11)
	sumDXGI := sha256.Sum256(dxgi)
	if err := writeDXVKManifest(dir, dxvkManifest{
		Version: "v9.9.9",
		Files: map[string]string{
			"d3d11.dll": hex.EncodeToString(sum11[:]),
			"dxgi.dll":  hex.EncodeToString(sumDXGI[:]),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := setDefaultWindowsLaunch(dir, exe); err != nil {
		t.Fatal(err)
	}
	manifest, err := readDXVKManifest(dir)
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
	if err := restoreDXVKBackups(dir); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{shortcut, filepath.Join(dir, "d3d11.dll"), filepath.Join(dir, "dxgi.dll"), filepath.Join(dir, dxvkManifestFile)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", path, err)
		}
	}
}

func TestLaunchOnlySetup(t *testing.T) {
	dir := t.TempDir()
	makeUnityGame(t, dir, "Game")
	if code := processWindowsLaunchOnly(dir); code != 0 {
		t.Fatalf("processWindowsLaunchOnly exit %d", code)
	}
	manifest, err := readDXVKManifest(dir)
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
	if err := restoreDXVKBackups(dir); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{shortcut, filepath.Join(dir, dxvkManifestFile)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still exists: %v", path, err)
		}
	}
}

func TestRestoreCorruptManifestFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), []byte("installed-dll"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, dxvkManifestFile), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := restoreDXVKBackups(dir); err == nil {
		t.Fatal("expected corrupt manifest error")
	}
	if _, err := os.Stat(filepath.Join(dir, dxvkManifestFile)); err != nil {
		t.Fatalf("manifest should be kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "d3d11.dll")); err != nil {
		t.Fatalf("DLL should be kept: %v", err)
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
	if err := os.WriteFile(filepath.Join(dir, "Game.exe"), peStub(0xAA64), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code, ok := resolveWindowsGame(dir); ok || code != 3 {
		t.Fatalf("ARM64 accepted: ok=%v code=%d", ok, code)
	}
}

func TestInstallDXVKDoesNotBackupExistingDXVK(t *testing.T) {
	gameDir := t.TempDir()
	oldD3D11 := peStub(0x8664)
	oldDXGI := peStub(0x8664)
	if err := os.WriteFile(filepath.Join(gameDir, "d3d11.dll"), oldD3D11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, "dxgi.dll"), oldDXGI, 0o644); err != nil {
		t.Fatal(err)
	}
	sumOld11 := sha256.Sum256(oldD3D11)
	sumOldDXGI := sha256.Sum256(oldDXGI)
	if err := writeDXVKManifest(gameDir, dxvkManifest{
		Version: "v1.0.0",
		Files: map[string]string{
			"d3d11.dll": hex.EncodeToString(sumOld11[:]),
			"dxgi.dll":  hex.EncodeToString(sumOldDXGI[:]),
		},
	}); err != nil {
		t.Fatal(err)
	}
	payloadDir := t.TempDir()
	newD3D11 := append(peStub(0x8664), 1)
	newDXGI := append(peStub(0x8664), 2)
	if err := os.WriteFile(filepath.Join(payloadDir, "d3d11.dll"), newD3D11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "dxgi.dll"), newDXGI, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installDXVKFiles(gameDir, payloadDir, "v9.9.9", "x64"); err != nil {
		t.Fatal(err)
	}
	if err := installDXVKFiles(gameDir, payloadDir, "v9.9.9", "x64"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		if _, err := os.Stat(filepath.Join(gameDir, name+".unity-renderer.bak")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("existing DXVK was backed up as original: %s", name)
		}
	}
}
