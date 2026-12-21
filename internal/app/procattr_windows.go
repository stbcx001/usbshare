//go:build windows

package app

import "syscall"

var syscallHideWindow = syscall.SysProcAttr{CreationFlags: 0x08000000}
