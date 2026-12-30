//go:build windows

package compat

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	layersSubKey           = `Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers`
	disableFullscreenToken = "DISABLEDXMAXIMIZEDWINDOWEDMODE"
	hkeyCurrentUser        = uintptr(0x80000001)
	keyQueryValue          = 0x0001
	keySetValue            = 0x0002
	regSZ                  = 1
	errorFileNotFound      = uintptr(2)
	errorSuccess           = uintptr(0)
)

var (
	modAdvapi32         = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegOpenKeyExW   = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueEx = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW  = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey     = modAdvapi32.NewProc("RegCloseKey")
)

func openLayersKey(create, write bool) (uintptr, error) {
	subkey, err := syscall.UTF16PtrFromString(layersSubKey)
	if err != nil {
		return 0, err
	}
	var key uintptr
	access := uintptr(keyQueryValue)
	if create || write {
		access |= keySetValue
	}
	if create {
		var disposition uint32
		r, _, _ := procRegCreateKeyExW.Call(
			hkeyCurrentUser,
			uintptr(unsafe.Pointer(subkey)),
			0,
			0,
			0,
			access,
			0,
			uintptr(unsafe.Pointer(&key)),
			uintptr(unsafe.Pointer(&disposition)),
		)
		runtime.KeepAlive(subkey)
		if r != errorSuccess {
			return 0, fmt.Errorf("打开注册表 AppCompatFlags\\Layers 失败 (Win32 %d)", r)
		}
		return key, nil
	}
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subkey)),
		0,
		access,
		uintptr(unsafe.Pointer(&key)),
	)
	runtime.KeepAlive(subkey)
	if r == errorFileNotFound {
		return 0, os.ErrNotExist
	}
	if r != errorSuccess {
		return 0, fmt.Errorf("打开注册表 AppCompatFlags\\Layers 失败 (Win32 %d)", r)
	}
	return key, nil
}

func queryLayerValue(key uintptr, exePath string) (string, error) {
	name, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return "", err
	}
	var typ uint32
	var size uint32
	r, _, _ := procRegQueryValueEx.Call(
		key,
		uintptr(unsafe.Pointer(name)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	runtime.KeepAlive(name)
	if r == errorFileNotFound {
		return "", os.ErrNotExist
	}
	if r != errorSuccess {
		return "", fmt.Errorf("读取注册表兼容性标记失败 (Win32 %d)", r)
	}
	if size == 0 {
		return "", nil
	}
	buf := make([]uint16, (size+1)/2)
	size = uint32(len(buf) * 2)
	r, _, _ = procRegQueryValueEx.Call(
		key,
		uintptr(unsafe.Pointer(name)),
		0,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	runtime.KeepAlive(name)
	if r != errorSuccess {
		return "", fmt.Errorf("读取注册表兼容性标记失败 (Win32 %d)", r)
	}
	n := int(size) / 2
	if n > len(buf) {
		n = len(buf)
	}
	for n > 0 && buf[n-1] == 0 {
		n--
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

func setLayerValue(key uintptr, exePath, value string) error {
	name, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	data, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	r, _, _ := procRegSetValueExW.Call(
		key,
		uintptr(unsafe.Pointer(name)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)*2),
	)
	runtime.KeepAlive(name)
	runtime.KeepAlive(data)
	if r != errorSuccess {
		return fmt.Errorf("写入注册表兼容性标记失败 (Win32 %d)", r)
	}
	return nil
}

func deleteLayerValue(key uintptr, exePath string) error {
	name, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteValueW.Call(key, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if r == errorFileNotFound {
		return os.ErrNotExist
	}
	if r != errorSuccess {
		return fmt.Errorf("删除注册表兼容性标记失败 (Win32 %d)", r)
	}
	return nil
}

func hasFullscreenToken(value string) bool {
	for _, field := range strings.Fields(value) {
		if strings.EqualFold(field, disableFullscreenToken) {
			return true
		}
	}
	return false
}

func addFullscreenToken(value string) (string, bool) {
	fields := strings.Fields(value)
	for _, field := range fields {
		if strings.EqualFold(field, disableFullscreenToken) {
			return value, false
		}
	}
	if len(fields) == 0 {
		fields = []string{"~"}
	}
	fields = append(fields, disableFullscreenToken)
	return strings.Join(fields, " "), true
}

func removeFullscreenToken(value string) (string, bool) {
	fields := strings.Fields(value)
	kept := make([]string, 0, len(fields))
	removed := false
	for _, field := range fields {
		if strings.EqualFold(field, disableFullscreenToken) {
			removed = true
			continue
		}
		kept = append(kept, field)
	}
	if !removed {
		return value, false
	}
	if len(kept) == 1 && kept[0] == "~" {
		kept = nil
	}
	return strings.Join(kept, " "), true
}

// DisableFullscreenOptimizations adds the Windows per-exe
// "Disable fullscreen optimizations" compatibility flag. It reports whether
// this call added a flag that was not present before.
func DisableFullscreenOptimizations(exePath string) (bool, error) {
	key, err := openLayersKey(true, true)
	if err != nil {
		return false, err
	}
	defer procRegCloseKey.Call(key)

	value, err := queryLayerValue(key, exePath)
	if errors.Is(err, os.ErrNotExist) {
		value = ""
	} else if err != nil {
		return false, err
	}
	updated, changed := addFullscreenToken(value)
	if !changed {
		return false, nil
	}
	if err := setLayerValue(key, exePath, updated); err != nil {
		return false, err
	}
	return true, nil
}

// RemoveDisableFullscreenOptimizations removes only the
// "Disable fullscreen optimizations" token and preserves other compatibility
// flags for the same executable.
func RemoveDisableFullscreenOptimizations(exePath string) (bool, error) {
	key, err := openLayersKey(false, true)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer procRegCloseKey.Call(key)

	value, err := queryLayerValue(key, exePath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	updated, removed := removeFullscreenToken(value)
	if !removed {
		return false, nil
	}
	if updated == "" {
		if err := deleteLayerValue(key, exePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		return true, nil
	}
	if err := setLayerValue(key, exePath, updated); err != nil {
		return false, err
	}
	return true, nil
}

func HasDisableFullscreenOptimizations(exePath string) (bool, error) {
	key, err := openLayersKey(false, false)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer procRegCloseKey.Call(key)

	value, err := queryLayerValue(key, exePath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return hasFullscreenToken(value), nil
}
