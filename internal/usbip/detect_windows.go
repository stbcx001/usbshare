//go:build windows

package usbip

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// serviceState 通过服务控制管理器查询服务状态（不依赖外部 sc.exe）。
func serviceState(name string) string {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "未知"
	}
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "未知"
	}
	defer windows.CloseServiceHandle(scm)
	svc, err := windows.OpenService(scm, namePtr, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return "服务未安装"
	}
	defer windows.CloseServiceHandle(svc)
	var status windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(svc, &status); err != nil {
		return "未知"
	}
	switch status.CurrentState {
	case windows.SERVICE_RUNNING:
		return "运行中"
	case windows.SERVICE_STOPPED:
		return "已停止"
	case windows.SERVICE_START_PENDING:
		return "启动中"
	case windows.SERVICE_STOP_PENDING:
		return "停止中"
	case windows.SERVICE_PAUSED:
		return "已暂停"
	default:
		return "未知"
	}
}

// isAdmin 判断当前进程是否以管理员（提升）权限运行。
func isAdmin() bool {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()

	const tokenElevation = 20 // TOKEN_INFORMATION_CLASS.TokenElevation
	var elevated uint32
	var retLen uint32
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
