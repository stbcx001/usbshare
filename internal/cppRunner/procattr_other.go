//go:build !windows

package cppRunner

import "syscall"

var syscallHideWindow = syscall.SysProcAttr{}
