//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRunInstallerElevatedExitCode 验证 ShellExecuteExW(runas) 能启动子进程、
// 等待其退出并正确取回退出码（用 .cmd 脚本模拟安装程序，避免真实安装）。
//
// 注意：以管理员身份运行时 runas 不会弹 UAC；若以普通用户运行且无人确认 UAC，
// 该测试可能阻塞，可用 -short 跳过。
func TestRunInstallerElevatedExitCode(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过需要管理员/交互授权的测试")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "exit7.cmd")
	if err := os.WriteFile(script, []byte("@exit /b 7\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	code, err := runInstallerElevated(script)
	if err != nil {
		t.Fatalf("runInstallerElevated: %v", err)
	}
	if code != 7 {
		t.Fatalf("exit code = %d, want 7", code)
	}
}
