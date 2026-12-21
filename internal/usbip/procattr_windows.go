//go:build windows

package usbip

import "syscall"

// CREATE_NO_WINDOW：GUI 应用调用命令行工具时不弹出黑色控制台窗口。
const createNoWindow = 0x08000000

var syscallHideWindow = syscall.SysProcAttr{CreationFlags: createNoWindow}
