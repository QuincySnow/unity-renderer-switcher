package shortcut

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"unity-renderer-switcher/internal/testutil"
)

func TestWriteWindowsShortcut(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Game.exe")
	testutil.WriteTestExe(t, target, 0x8664)
	shortcut := filepath.Join(dir, "Game_D3D11_DXVK.lnk")
	if err := WriteWindowsShortcut(shortcut, target, dir, []string{"-force-d3d11"}); err != nil {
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
	for _, want := range []string{"-force-d3d11", "Game.exe"} {
		encoded := utf16z(want)
		encoded = encoded[:len(encoded)-2]
		if !bytes.Contains(data, encoded) {
			t.Fatalf("shortcut missing UTF-16 string %q", want)
		}
	}
	linkInfoOff := 76
	if runtime.GOOS == "windows" {
		flags := binary.LittleEndian.Uint32(data[20:24])
		if flags&0x1 == 0 {
			t.Fatal("shortcut missing LinkTargetIDList (not executable by Windows Shell)")
		}
		idListSize := int(binary.LittleEndian.Uint16(data[linkInfoOff : linkInfoOff+2]))
		linkInfoOff += 2 + idListSize
	}
	if linkInfoOff+0x24 > len(data) {
		t.Fatalf("shortcut truncated at LinkInfo offset %d", linkInfoOff)
	}
	if header := binary.LittleEndian.Uint32(data[linkInfoOff+4:]); header != 0x1C && header != 0x24 {
		t.Fatalf("LinkInfoHeaderSize = %#x", header)
	}
	if size := binary.LittleEndian.Uint32(data[linkInfoOff:]); int(size) <= 0x1C || linkInfoOff+int(size) > len(data) {
		t.Fatalf("LinkInfoSize = %#x", size)
	}
}
