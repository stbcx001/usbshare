//go:build !windows

package usbip

// serviceState 在非 Windows 平台没有 Windows 服务概念。
func serviceState(name string) string { return "" }

// isAdmin 在非 Windows 平台不做判断。
func isAdmin() bool { return false }
