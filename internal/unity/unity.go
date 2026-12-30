package unity

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var (
	ErrNotPE  = errors.New("not a Windows PE")
	ErrNotX86 = errors.New("not an x86/x64 Windows PE")
)

func IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasUnityEngineDLL(managedDir string) bool {
	entries, err := os.ReadDir(managedDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := strings.ToLower(entry.Name())
		if strings.HasPrefix(name, "unityengine") && strings.HasSuffix(name, ".dll") {
			return true
		}
	}
	return false
}

// hasUnityDataArchive reports whether the data directory carries Unity's player data.
// Standard builds keep it in globalgamemanagers; single-archive builds pack everything
// into data.unity3d (or another *.unity3d) and have no globalgamemanagers on disk.
func hasUnityDataArchive(dataDir string) bool {
	if IsFile(filepath.Join(dataDir, "globalgamemanagers")) {
		return true
	}
	if IsFile(filepath.Join(dataDir, "data.unity3d")) {
		return true
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".unity3d") {
			return true
		}
	}
	return false
}

// HasUnityLayout checks the <Name>.exe + <Name>_Data + UnityPlayer.dll layout.
// Both Mono (Managed/UnityEngine*.dll) and IL2CPP (GameAssembly.dll + il2cpp_data) builds are accepted.
func HasUnityLayout(dir, base string) bool {
	dataDir := filepath.Join(dir, base+"_Data")
	if !IsDir(dataDir) || !IsFile(filepath.Join(dir, "UnityPlayer.dll")) {
		return false
	}
	if !hasUnityDataArchive(dataDir) {
		return false
	}
	for _, name := range []string{"ScriptingAssemblies.json", "boot.config"} {
		if !IsFile(filepath.Join(dataDir, name)) {
			return false
		}
	}
	if hasUnityEngineDLL(filepath.Join(dataDir, "Managed")) {
		return true
	}
	return IsFile(filepath.Join(dir, "GameAssembly.dll")) && IsDir(filepath.Join(dataDir, "il2cpp_data"))
}

// PEMachine reads the PE machine field after validating the MZ header.
func PEMachine(path string) (uint16, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, ErrNotPE
	}
	defer f.Close()
	var mz [2]byte
	if _, err := io.ReadFull(f, mz[:]); err != nil || string(mz[:]) != "MZ" {
		return 0, ErrNotPE
	}
	var offBytes [4]byte
	if _, err := f.ReadAt(offBytes[:], 60); err != nil {
		return 0, ErrNotPE
	}
	off := binary.LittleEndian.Uint32(offBytes[:])
	if off > 1<<30 {
		return 0, ErrNotPE
	}
	var machine [2]byte
	if _, err := f.ReadAt(machine[:], int64(off)+4); err != nil {
		return 0, ErrNotPE
	}
	return binary.LittleEndian.Uint16(machine[:]), nil
}

// CheckWindowsPE validates the MZ header and x86/x64 machine type.
func CheckWindowsPE(path string) error {
	machine, err := PEMachine(path)
	if err != nil {
		return err
	}
	switch machine {
	case 0x8664, 0x014c:
		return nil
	default:
		return ErrNotX86
	}
}

// FindNativeExes locates standard Unity entry executables under path.
func FindNativeExes(path string) []string {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		var result []string
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if strings.HasPrefix(lower, "unitycrashhandler") ||
				strings.HasPrefix(lower, "unityinstaller") ||
				strings.HasPrefix(lower, "uninstall") ||
				strings.HasPrefix(lower, "unityvulcan") {
				continue
			}
			base := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			if HasUnityLayout(path, base) {
				result = append(result, filepath.Join(path, entry.Name()))
			}
		}
		sort.Strings(result)
		return result
	}
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil
	}
	dir := filepath.Dir(path)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if HasUnityLayout(dir, base) {
		return []string{path}
	}
	return nil
}

func ResolvePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}
