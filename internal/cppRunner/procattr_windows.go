//go:build windows

package cppRunner

import "syscall"

// 隐藏子进程控制台窗口，避免弹出黑框。
var syscallHideWindow = syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
