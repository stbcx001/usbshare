package usbip

import (
	"os/exec"
	"regexp"
	"strings"
)

// 常见安装路径（winget / MSI 默认位置）。
var (
	hostCandidates = []string{
		`usbipd.exe`,
		`C:\Program Files\usbipd-win\usbipd.exe`,
		`C:\Program Files (x86)\usbipd-win\usbipd.exe`,
	}
	clientCandidates = []string{
		`usbip.exe`,
		`C:\Program Files\USBip\usbip.exe`,
		`C:\Program Files (x86)\USBip\usbip.exe`,
	}
)

// versionRE 从 --version 输出中提取形如 5.3.0 / 0.9.8.1 的版本号。
var versionRE = regexp.MustCompile(`\d+\.\d+(?:\.\d+)*`)

func findFirst(candidates []string) string {
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func toolVersion(path string) string {
	if path == "" {
		return ""
	}
	cmd := exec.Command(path, "--version")
	// 关键：GUI 程序启动控制台子进程时若不带 CREATE_NO_WINDOW，
	// 会弹出一个一闪而过的控制台窗口并抢走前台焦点，表现为应用窗口“抖动/失焦”。
	// 与其它 usbipd/usbip 调用保持一致，隐藏子进程窗口。
	cmd.SysProcAttr = &syscallHideWindow
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if s == "" {
		if err != nil {
			return ""
		}
		return ""
	}
	// usbipd 的 --version 输出可能很长（如 5.3.0-54+Branch.master.Sha...），
	// 只保留版本号主干，便于界面展示。
	line := firstLine(s)
	if v := versionRE.FindString(line); v != "" {
		return v
	}
	if len(line) > 32 {
		line = line[:32] + "…"
	}
	return line
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// DetectTools 探测两端工具的安装状态。
func DetectTools() ToolStatus {
	hostPath := findFirst(hostCandidates)
	clientPath := findFirst(clientCandidates)
	return ToolStatus{
		HostTool: ToolInfo{
			Name:      "usbipd-win (服务端)",
			Role:      "host",
			Installed: hostPath != "",
			Path:      hostPath,
			Version:   toolVersion(hostPath),
			Service:   serviceState("usbipd"),
		},
		ClientTool: ToolInfo{
			Name:      "usbip-win2 (客户端)",
			Role:      "client",
			Installed: clientPath != "",
			Path:      clientPath,
			Version:   toolVersion(clientPath),
		},
		IsAdmin: isAdmin(),
	}
}
