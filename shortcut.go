package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// writeWindowsShortcut writes a minimal Shell Link (.lnk) pointing to target with arguments.
func writeWindowsShortcut(shortcutPath, target, workingDir string, args []string) error {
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

	return writeFileReplacing(shortcutPath, buf, 0o644)
}

func buildLinkInfo(target string) []byte {
	var vol []byte
	appendU32 := func(dst *[]byte, v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		*dst = append(*dst, b[:]...)
	}
	appendU32(&vol, 17)   // VolumeIDSize
	appendU32(&vol, 3)    // DRIVE_FIXED
	appendU32(&vol, 0)    // DriveSerialNumber
	appendU32(&vol, 0x10) // VolumeLabelOffset
	vol = append(vol, 0)  // empty label

	localANSI := append(asciiBytes(target), 0)
	suffixANSI := []byte{0}
	localUnicode := utf16z(target)
	suffixUnicode := []byte{0, 0}

	headerSize := uint32(0x24)
	volOffset := headerSize
	localOffset := volOffset + uint32(len(vol))
	suffixOffset := localOffset + uint32(len(localANSI))
	localUnicodeOffset := suffixOffset + uint32(len(suffixANSI))
	suffixUnicodeOffset := localUnicodeOffset + uint32(len(localUnicode))
	size := suffixUnicodeOffset + uint32(len(suffixUnicode))

	out := make([]byte, 0, size)
	appendU32(&out, size)
	appendU32(&out, headerSize)
	appendU32(&out, 1) // VolumeIDAndLocalBasePath
	appendU32(&out, volOffset)
	appendU32(&out, localOffset)
	appendU32(&out, 0) // CommonNetworkRelativeLinkOffset
	appendU32(&out, suffixOffset)
	appendU32(&out, localUnicodeOffset)
	appendU32(&out, suffixUnicodeOffset)
	out = append(out, vol...)
	out = append(out, localANSI...)
	out = append(out, suffixANSI...)
	out = append(out, localUnicode...)
	out = append(out, suffixUnicode...)
	if uint32(len(out)) != size {
		panic("shortcut link info size mismatch")
	}
	return out
}

func asciiBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0x7f {
			out = append(out, '?')
		} else {
			out = append(out, byte(r))
		}
	}
	return out
}

func utf16z(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, (len(units)+1)*2)
	for _, unit := range units {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return append(out, 0, 0)
}

func quoteWindowsArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('"')
	return b.String()
}

func safeShortcutName(name string) bool {
	return name != "" && filepath.Base(name) == name && name != "." && name != ".." &&
		!strings.ContainsAny(name, `/\`)
}

func removeManifestShortcut(dir string, manifest dxvkManifest) error {
	if !safeShortcutName(manifest.Shortcut) {
		return nil
	}
	err := os.Remove(filepath.Join(dir, manifest.Shortcut))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
