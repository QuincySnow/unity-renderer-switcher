package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func makeUnityGame(t *testing.T, dir, base string) string {
	t.Helper()
	data := filepath.Join(dir, base+"_Data")
	if err := os.MkdirAll(filepath.Join(data, "Managed"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"globalgamemanagers", "ScriptingAssemblies.json", "boot.config"} {
		if err := os.WriteFile(filepath.Join(data, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "Managed", "UnityEngine.dll"), []byte("Unity"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "UnityPlayer.dll"), []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	stub := make([]byte, 128)
	copy(stub[0:2], "MZ")
	stub[60] = 64
	stub[68] = 0x64
	stub[69] = 0x86
	exe := filepath.Join(dir, base+".exe")
	if err := os.WriteFile(exe, stub, 0o644); err != nil {
		t.Fatal(err)
	}
	return exe
}

func loadYAMLMap(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestBottlesSmoke(t *testing.T) {
	data := filepath.Join(t.TempDir(), "bottles")
	bottleDir := filepath.Join(data, "bottles", "Demo")
	game := filepath.Join(bottleDir, "drive_c", "Games", "Test Game")
	if err := os.MkdirAll(game, 0o755); err != nil {
		t.Fatal(err)
	}
	makeUnityGame(t, game, "Demo")
	before := map[string]any{
		"Name":       "Demo",
		"Path":       bottleDir,
		"Parameters": map[string]any{"dxvk": true, "vkd3d": true},
		"External_Programs": map[string]any{
			"wood":  map[string]any{"id": "wood", "path": `C:\Games\Test Game\Demo.exe`, "arguments": "--old", "dxvk": true},
			"other": map[string]any{"id": "other", "path": `C:\Other.exe`, "arguments": "--keep"},
		},
	}
	beforeBytes, err := yaml.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bottleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(bottleDir, "bottle.yml")
	if err := os.WriteFile(config, beforeBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOTTLES_DATA_DIR", data)

	call := func(args ...string) int {
		return runBottles(append([]string{game, "--bottle", "Demo"}, args...))
	}
	if code := call("--dxvk"); code != 0 {
		t.Fatalf("--dxvk exit code %d", code)
	}
	after := loadYAMLMap(t, config)
	programs := after["External_Programs"].(map[string]any)
	wood := programs["wood"].(map[string]any)
	if wood["arguments"] != "--old -force-d3d11" {
		t.Fatalf("arguments = %#v", wood["arguments"])
	}
	if wood["dxvk"] != true {
		t.Fatal("Linux mode must preserve DXVK")
	}
	if !reflect.DeepEqual(after["Parameters"], before["Parameters"]) {
		t.Fatal("bottle parameters changed")
	}
	if !reflect.DeepEqual(programs["other"], before["External_Programs"].(map[string]any)["other"]) {
		t.Fatal("other program changed")
	}

	configBytes, _ := os.ReadFile(config)
	if code := call("--check"); code != 0 {
		t.Fatalf("--check exit code %d", code)
	}
	configAfterCheck, _ := os.ReadFile(config)
	if string(configBytes) != string(configAfterCheck) {
		t.Fatal("--check modified the config")
	}

	if code := call("--dxvk"); code != 0 {
		t.Fatalf("second --dxvk exit code %d", code)
	}
	if !reflect.DeepEqual(loadYAMLMap(t, config), after) {
		t.Fatal("must be idempotent")
	}

	if code := call("--restore"); code != 0 {
		t.Fatalf("--restore exit code %d", code)
	}
	if !reflect.DeepEqual(loadYAMLMap(t, config), before) {
		t.Fatal("restore did not recover original config")
	}
	journal := journalPath(config)
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal still exists after restore: %v", err)
	}
}

func TestBottlesInteractive(t *testing.T) {
	data := filepath.Join(t.TempDir(), "bottles")
	bottleDir := filepath.Join(data, "bottles", "Demo")
	game := filepath.Join(bottleDir, "drive_c", "Games", "Test Game")
	if err := os.MkdirAll(game, 0o755); err != nil {
		t.Fatal(err)
	}
	makeUnityGame(t, game, "Demo")
	before := map[string]any{
		"Name": "Demo",
		"Path": bottleDir,
		"External_Programs": map[string]any{
			"wood": map[string]any{"id": "wood", "path": `C:\Games\Test Game\Demo.exe`, "arguments": "--old"},
		},
	}
	beforeBytes, err := yaml.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bottleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(bottleDir, "bottle.yml")
	if err := os.WriteFile(config, beforeBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOTTLES_DATA_DIR", data)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString("1\n" + game + "\nDemo\n"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	oldStdin := os.Stdin
	os.Stdin = r
	defer func() {
		os.Stdin = oldStdin
		r.Close()
	}()
	if code := runBottles(nil); code != 0 {
		t.Fatalf("interactive exit code %d", code)
	}
	after := loadYAMLMap(t, config)
	wood := after["External_Programs"].(map[string]any)["wood"].(map[string]any)
	if wood["arguments"] != "--old -force-d3d11" {
		t.Fatalf("arguments = %#v", wood["arguments"])
	}
}

func TestBottlesJournalFailureKeepsConfig(t *testing.T) {
	data := filepath.Join(t.TempDir(), "bottles")
	bottleDir := filepath.Join(data, "bottles", "Demo")
	game := filepath.Join(bottleDir, "drive_c", "Games", "Test Game")
	if err := os.MkdirAll(game, 0o755); err != nil {
		t.Fatal(err)
	}
	makeUnityGame(t, game, "Demo")
	before := map[string]any{
		"Name": "Demo",
		"Path": bottleDir,
		"External_Programs": map[string]any{
			"wood": map[string]any{"id": "wood", "path": `C:\Games\Test Game\Demo.exe`, "arguments": "--old"},
		},
	}
	beforeBytes, err := yaml.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bottleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(bottleDir, "bottle.yml")
	if err := os.WriteFile(config, beforeBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOTTLES_DATA_DIR", data)
	journal := journalPath(config)
	if err := os.Mkdir(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(journal, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runBottles([]string{game, "--bottle", "Demo", "--dxvk"}); code != 5 {
		t.Fatalf("exit code = %d, want 5", code)
	}
	afterBytes, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatal("config changed even though journal write failed")
	}
}

func TestForceSet(t *testing.T) {
	if got := forceSet(""); got != flagD3D11 {
		t.Fatalf("empty arguments: %q", got)
	}
	if got := forceSet("--path \"a b\""); got != "--path \"a b\" "+flagD3D11 {
		t.Fatalf("append: %q", got)
	}
	if got := forceSet("--old -force-d3d11"); got != "--old -force-d3d11" {
		t.Fatalf("must not duplicate flag: %q", got)
	}
}
