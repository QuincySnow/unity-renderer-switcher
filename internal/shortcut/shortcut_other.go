//go:build !windows

package shortcut

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"unity-renderer-switcher/internal/fsutil"
)

// WriteWindowsShortcut writes a minimal Shell Link (.lnk) pointing to target with arguments.
// This fallback is used on non-Windows platforms; Windows uses the Shell COM API.
func WriteWindowsShortcut(shortcutPath, target, workingDir string, args []string) error {
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	workingAbs, err := filepath.Abs(workingDir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(filepath.Dir(shortcutPath), targetAbs)
	if err != nil {
		rel = filepath.Base(targetAbs)
	}
	argLine := make([]string, len(args))
	for i, arg := range args {
		argLine[i] = quoteWindowsArg(arg)
	}
	arguments := strings.Join(argLine, " ")

	var buf []byte
	put32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		buf = append(buf, b[:]...)
	}
	put16 := func(v uint16) {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], v)
		buf = append(buf, b[:]...)
	}
	putStringData := func(s string) {
		units := utf16.Encode([]rune(s))
		put16(uint16(len(units)))
		for _, unit := range units {
			put16(unit)
		}
	}

	flags := uint32(0x2 | 0x4 | 0x8 | 0x10 | 0x20 | 0x80) // LinkInfo, Name, RelativePath, WorkingDir, Arguments, IsUnicode
	put32(0x4C)                                           // HeaderSize
	buf = append(buf, []byte{
		0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
	}...) // CLSID_ShellLink
	put32(flags)
	put32(0x20) // FILE_ATTRIBUTE_ARCHIVE
	for i := 0; i < 3; i++ {
		put32(0)
		put32(0)
	}
	var fileSize uint32
	if info, err := os.Stat(targetAbs); err == nil && info.Size() > 0 {
		fileSize = uint32(info.Size())
	}
	put32(fileSize)
	put32(0) // IconIndex
	put32(1) // SW_SHOWNORMAL
	put16(0) // Hotkey
	put16(0) // Reserved
	put32(0) // Reserved2
	put32(0) // Reserved3

	linkInfo := buildLinkInfo(targetAbs)
	buf = append(buf, linkInfo...)

	putStringData(strings.TrimSuffix(filepath.Base(targetAbs), filepath.Ext(targetAbs))) // Name
	putStringData(rel)                                                                   // RelativePath
	putStringData(workingAbs)                                                            // WorkingDir
	putStringData(arguments)                                                             // Arguments

	return fsutil.WriteFileReplacing(shortcutPath, buf, 0o644)
}
