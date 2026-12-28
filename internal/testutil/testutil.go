package testutil

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// PeStub builds a tiny fake PE image with the given machine type.
func PeStub(machine uint16) []byte {
	stub := make([]byte, 128)
	copy(stub[0:2], "MZ")
	binary.LittleEndian.PutUint32(stub[60:64], 64)
	binary.LittleEndian.PutUint16(stub[68:70], machine)
	return stub
}

// WriteTestExe writes a test executable. On Windows the Shell rejects shortcuts to
// malformed PE files, so shortcut tests need a real executable image.
func WriteTestExe(t testing.TB, path string, machine uint16) {
	t.Helper()
	var data []byte
	if runtime.GOOS == "windows" && machine == 0x8664 {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		data, err = os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		data = PeStub(machine)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// MakeUnityGame creates a minimal Unity game layout and returns its exe path.
func MakeUnityGame(t testing.TB, dir, base string) string {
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
	exe := filepath.Join(dir, base+".exe")
	WriteTestExe(t, exe, 0x8664)
	return exe
}
