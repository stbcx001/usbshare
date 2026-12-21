//go:build windows

package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swShowNormal          = 1
	// 3010 = ERROR_SUCCESS_REBOOT_REQUIRED（MSI 安装成功但要求重启）
	exitCodeRebootRequired = 3010
)

// shellExecuteInfo 对应 Win32 SHELLEXECUTEINFOW 结构。
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         windows.Handle
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     windows.Handle
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    windows.Handle
	dwHotKey     uint32
	hIconOrMon   windows.Handle
	hProcess     windows.Handle
}

// currentElevated 判断当前进程是否已具备管理员权限（提升令牌）。
func currentElevated() bool {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()
	const tokenElevation = 20 // TOKEN_INFORMATION_CLASS.TokenElevation
	var elevated, retLen uint32
	modAdvapi32 := windows.NewLazySystemDLL("advapi32.dll")
	procGetTokenInformation := modAdvapi32.NewProc("GetTokenInformation")
	r1, _, _ := procGetTokenInformation.Call(
		uintptr(token),
		tokenElevation,
		uintptr(unsafe.Pointer(&elevated)),
		4,
		uintptr(unsafe.Pointer(&retLen)),
	)
	return r1 != 0 && elevated != 0
}

// runInstallerElevated 以管理员身份运行安装包并等待其退出，返回进程退出码。
//
// 当前进程已是管理员时直接以 open 启动（无需 UAC）；否则使用 runas 触发 UAC 提权。
// 对 .msi 文件，ShellExecute 会自动交给 Windows Installer 打开标准安装向导；
// 对 .exe 文件（如 usbip-win2 的 NSIS 安装程序），直接启动安装向导。
func runInstallerElevated(path string) (uint32, error) {
	verbName := "runas"
	if currentElevated() {
		verbName = "open"
	}
	verb, err := windows.UTF16PtrFromString(verbName)
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(path))

	sei := shellExecuteInfo{
		cbSize:      uint32(unsafe.Sizeof(shellExecuteInfo{})),
		fMask:       seeMaskNoCloseProcess,
		lpVerb:      verb,
		lpFile:      file,
		lpDirectory: dir,
		nShow:       swShowNormal,
	}
	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if callErr == windows.ERROR_CANCELLED {
			return 0, errors.New("已取消管理员授权，未执行安装")
		}
		return 0, fmt.Errorf("启动安装程序失败: %v", callErr)
	}
	h := sei.hProcess
	if h == 0 {
		return 0, nil
	}
	defer windows.CloseHandle(h)
	if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil {
		return 0, fmt.Errorf("等待安装程序退出失败: %w", err)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return 0, fmt.Errorf("读取安装程序退出码失败: %w", err)
	}
	return code, nil
}

// shellExecuteRunas 以管理员身份启动指定程序并立即返回（不等待）。
func shellExecuteRunas(file, params string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var paramsPtr *uint16
	if params != "" {
		if paramsPtr, err = windows.UTF16PtrFromString(params); err != nil {
			return err
		}
	}
	if err := windows.ShellExecute(0, verb, filePtr, paramsPtr, nil, swShowNormal); err != nil {
		if err == windows.ERROR_CANCELLED {
			return errors.New("已取消管理员授权")
		}
		return fmt.Errorf("启动失败: %v", err)
	}
	return nil
}

// messageBox 显示原生错误提示框。
func messageBox(title, text string) {
	titlePtr, _ := windows.UTF16PtrFromString(title)
	textPtr, _ := windows.UTF16PtrFromString(text)
	modUser32 := windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW := modUser32.NewProc("MessageBoxW")
	const mbIconError = 0x00000010
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), mbIconError)
}
