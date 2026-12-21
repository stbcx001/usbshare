package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// browserCandidates 按优先级列出支持 --app 模式的浏览器。
// Edge 通常随 Windows 预装，因此排在 Chrome 前面。
var browserCandidates = []string{
	`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
	`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	`C:\Program Files\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	`C:\Users\Administrator\AppData\Local\Google\Chrome\Application\chrome.exe`,
	`msedge.exe`,
	`chrome.exe`,
}

// FindAppBrowser 找到支持 --app 模式的浏览器可执行文件路径。
func FindAppBrowser() string {
	if runtime.GOOS != "windows" {
		for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
		return ""
	}
	for _, c := range browserCandidates {
		if strings.Contains(c, `\`) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		} else if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	// 从 LOCALAPPDATA 动态构造 Chrome 路径（适配不同用户名）
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		p := filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// OpenAppWindow 以浏览器应用模式（--app）打开 URL，呈现为无地址栏的独立窗口。
// 使用独立 user-data-dir，避免与用户日常浏览器窗口合并，确保独立应用体验。
func OpenAppWindow(url string) error {
	browser := FindAppBrowser()
	if browser == "" {
		// 回退：系统默认浏览器（无法保证 app 模式）
		return openSystem(url)
	}

	profileDir := filepath.Join(os.TempDir(), "usbshare-browser-profile")
	_ = os.MkdirAll(profileDir, 0755)

	args := []string{
		"--app=" + url,
		"--user-data-dir=" + profileDir,
		"--window-size=1360,900",
		"--window-position=80,60",
		"--disable-features=Translate",
		"--no-first-run",
		"--no-default-browser-check",
	}
	cmd := exec.Command(browser, args...)
	cmd.SysProcAttr = &syscallHideWindow
	return cmd.Start()
}

// openSystem 使用系统默认浏览器打开（app 模式的降级路径）。
func openSystem(url string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
