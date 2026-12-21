//go:build !windows

package app

import "syscall"

var syscallHideWindow = syscall.SysProcAttr{}
