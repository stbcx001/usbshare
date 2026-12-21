//go:build !windows

package usbip

import "syscall"

var syscallHideWindow = syscall.SysProcAttr{}
