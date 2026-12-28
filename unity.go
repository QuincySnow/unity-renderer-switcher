package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	errNotPE  = errors.New("not a Windows PE")
	errNotX86 = errors.New("not an x86/x64 Windows PE")
)

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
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

// hasUnityLayout checks the standard <Name>.exe + <Name>_Data + UnityPlayer.dll layout.
// Both Mono (Managed/UnityEngine*.dll) and IL2CPP (GameAssembly.dll + il2cpp_data) builds are accepted.
func hasUnityLayout(dir, base string) bool {
	dataDir := filepath.Join(dir, base+"_Data")
	for _, name := range []string{"globalgamemanagers", "ScriptingAssemblies.json", "boot.config"} {
		if !isFile(filepath.Join(dataDir, name)) {
			return false
		}
	}
	if !isFile(filepath.Join(dir, "UnityPlayer.dll")) {
		return false
	}
	if hasUnityEngineDLL(filepath.Join(dataDir, "Managed")) {
		return true
	}
	return isFile(filepath.Join(dir, "GameAssembly.dll")) && isDir(filepath.Join(dataDir, "il2cpp_data"))
}

// peMachine reads the PE machine field after validating the MZ header.
func peMachine(path string) (uint16, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, errNotPE
	}
	defer f.Close()
	var mz [2]byte
	if _, err := io.ReadFull(f, mz[:]); err != nil || string(mz[:]) != "MZ" {
		return 0, errNotPE
	}
	var offBytes [4]byte
	if _, err := f.ReadAt(offBytes[:], 60); err != nil {
		return 0, errNotPE
	}
	off := binary.LittleEndian.Uint32(offBytes[:])
	if off > 1<<30 {
		return 0, errNotPE
	}
	var machine [2]byte
	if _, err := f.ReadAt(machine[:], int64(off)+4); err != nil {
		return 0, errNotPE
	}
	return binary.LittleEndian.Uint16(machine[:]), nil
}

// checkWindowsPE validates the MZ header and x86/x64 machine type.
func checkWindowsPE(path string) error {
	machine, err := peMachine(path)
	if err != nil {
		return err
	}
	switch machine {
	case 0x8664, 0x014c:
		return nil
	default:
		return errNotX86
	}
}

func resolvePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}
