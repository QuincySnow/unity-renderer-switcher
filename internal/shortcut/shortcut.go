package shortcut

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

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

// SafeShortcutName reports whether name is a bare file name (no path separators).
func SafeShortcutName(name string) bool {
	return name != "" && filepath.Base(name) == name && name != "." && name != ".." &&
		!strings.ContainsAny(name, `/\`)
}
