//go:build windows

package shortcut

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
)

var (
	clsidShellLink = syscall.GUID{
		Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	iidIShellLinkW = syscall.GUID{
		Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	iidIPersistFile = syscall.GUID{
		Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
)

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	rpcEChangedMode         = 0x80010106
)

func hresultError(what string, hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return fmt.Errorf("%s 失败 (HRESULT 0x%08X)", what, uint32(hr))
}

func comCall(obj unsafe.Pointer, method int, args ...uintptr) uintptr {
	vtbl := *(**uintptr)(obj)
	fn := *(*uintptr)(unsafe.Add(unsafe.Pointer(vtbl), uintptr(method)*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 0, len(args)+1)
	callArgs = append(callArgs, uintptr(obj))
	callArgs = append(callArgs, args...)
	r, _, _ := syscall.SyscallN(fn, callArgs...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2)
	}
}

func comInit() (func(), error) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) < 0 {
		if uint32(hr) == rpcEChangedMode {
			return func() {}, nil
		}
		return nil, hresultError("初始化 COM", hr)
	}
	return func() { procCoUninitialize.Call() }, nil
}

func newShellLink() (unsafe.Pointer, error) {
	var link unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)),
		uintptr(unsafe.Pointer(&link)),
	)
	if err := hresultError("创建 ShellLink 对象", hr); err != nil {
		return nil, err
	}
	return link, nil
}

// WriteWindowsShortcut creates a real Shell Link via the IShellLinkW COM interface.
// A hand-written header without LinkTargetIDList is not executable by the Windows Shell.
func WriteWindowsShortcut(shortcutPath, target, workingDir string, args []string) error {
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	workingAbs, err := filepath.Abs(workingDir)
	if err != nil {
		return err
	}
	argLine := make([]string, len(args))
	for i, arg := range args {
		argLine[i] = quoteWindowsArg(arg)
	}
	arguments := strings.Join(argLine, " ")

	uninit, err := comInit()
	if err != nil {
		return err
	}
	defer uninit()

	link, err := newShellLink()
	if err != nil {
		return err
	}
	defer comRelease(link)

	targetPtr, err := syscall.UTF16PtrFromString(targetAbs)
	if err != nil {
		return err
	}
	hr := comCall(link, 20, uintptr(unsafe.Pointer(targetPtr))) // IShellLinkW::SetPath
	runtime.KeepAlive(targetPtr)
	if err := hresultError("设置快捷方式目标", hr); err != nil {
		return err
	}

	argsPtr, err := syscall.UTF16PtrFromString(arguments)
	if err != nil {
		return err
	}
	hr = comCall(link, 11, uintptr(unsafe.Pointer(argsPtr))) // IShellLinkW::SetArguments
	runtime.KeepAlive(argsPtr)
	if err := hresultError("设置快捷方式参数", hr); err != nil {
		return err
	}

	wdPtr, err := syscall.UTF16PtrFromString(workingAbs)
	if err != nil {
		return err
	}
	hr = comCall(link, 9, uintptr(unsafe.Pointer(wdPtr))) // IShellLinkW::SetWorkingDirectory
	runtime.KeepAlive(wdPtr)
	if err := hresultError("设置快捷方式工作目录", hr); err != nil {
		return err
	}

	var persist unsafe.Pointer
	hr = comCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&persist))) // QueryInterface
	if err := hresultError("获取 IPersistFile", hr); err != nil {
		return err
	}
	defer comRelease(persist)

	tmpPath := shortcutPath + ".unity-renderer.tmp.lnk"
	_ = os.Remove(tmpPath)
	tmpPtr, err := syscall.UTF16PtrFromString(tmpPath)
	if err != nil {
		return err
	}
	hr = comCall(persist, 6, uintptr(unsafe.Pointer(tmpPtr)), 1) // IPersistFile::Save
	runtime.KeepAlive(tmpPtr)
	if err := hresultError("保存快捷方式", hr); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Remove(shortcutPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, shortcutPath); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

func readWindowsShortcut(shortcutPath string) (target, arguments, workingDir string, err error) {
	uninit, err := comInit()
	if err != nil {
		return "", "", "", err
	}
	defer uninit()

	link, err := newShellLink()
	if err != nil {
		return "", "", "", err
	}
	defer comRelease(link)

	var persist unsafe.Pointer
	hr := comCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&persist)))
	if err := hresultError("获取 IPersistFile", hr); err != nil {
		return "", "", "", err
	}
	defer comRelease(persist)

	pathPtr, err := syscall.UTF16PtrFromString(shortcutPath)
	if err != nil {
		return "", "", "", err
	}
	hr = comCall(persist, 5, uintptr(unsafe.Pointer(pathPtr)), 0) // IPersistFile::Load, STGM_READ
	runtime.KeepAlive(pathPtr)
	if err := hresultError("读取快捷方式", hr); err != nil {
		return "", "", "", err
	}

	readWide := func(method int) (string, error) {
		buf := make([]uint16, 32768)
		hr := comCall(link, method, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if err := hresultError("读取快捷方式字段", hr); err != nil {
			return "", err
		}
		return syscall.UTF16ToString(buf), nil
	}
	if target, err = readWide(3); err != nil { // GetPath
		return "", "", "", err
	}
	if arguments, err = readWide(10); err != nil { // GetArguments
		return "", "", "", err
	}
	if workingDir, err = readWide(8); err != nil { // GetWorkingDirectory
		return "", "", "", err
	}
	return target, arguments, workingDir, nil
}
