//go:build windows

package shortcut

import (
	"path/filepath"
	"strings"
	"testing"

	"unity-renderer-switcher/internal/testutil"
)

func TestWriteWindowsShortcutResolvable(t *testing.T) {
	const flagD3D11 = "-force-d3d11"
	dir := t.TempDir()
	target := filepath.Join(dir, "Game.exe")
	testutil.WriteTestExe(t, target, 0x8664)
	shortcut := filepath.Join(dir, "Game_D3D11.lnk")
	if err := WriteWindowsShortcut(shortcut, target, dir, []string{flagD3D11}); err != nil {
		t.Fatal(err)
	}
	gotTarget, gotArgs, gotDir, err := readWindowsShortcut(shortcut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(gotTarget, target) {
		t.Fatalf("target = %q, want %q", gotTarget, target)
	}
	if gotArgs != flagD3D11 {
		t.Fatalf("arguments = %q, want %q", gotArgs, flagD3D11)
	}
	if !strings.EqualFold(gotDir, dir) {
		t.Fatalf("working dir = %q, want %q", gotDir, dir)
	}
}
