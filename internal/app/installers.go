package app

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	embedded "github.com/stbcx001/usbshare/internal/installers"
)

// InstallerInfo 描述某一个角色的安装包（服务端 MSI / 客户端安装程序）的状态。
type InstallerInfo struct {
	Role   string `json:"role"`   // host 或 client
	Label  string `json:"label"`  // 界面显示名
	File   string `json:"file"`   // 完整路径
	Name   string `json:"name"`   // 文件名
	Size   int64  `json:"size"`   // 字节数
	Exists bool   `json:"exists"` // 安装包是否就位
}

// Installers 描述服务端/客户端安装包的位置。
//
// Source 为 "embedded" 时表示安装包内嵌在 exe 中（已释放到 Dir 供安装程序调用）；
// 为 "external" 时表示来自外部 installers 目录（--installers-dir 指定或兜底发现）。
type Installers struct {
	Dir    string        `json:"dir"`
	Source string        `json:"source"` // embedded 或 external
	Host   InstallerInfo `json:"host"`
	Client InstallerInfo `json:"client"`
}

var (
	hostPatterns   = []string{"usbipd-win*.msi", "usbipd*.msi"}
	clientPatterns = []string{"USBip-*.exe", "usbip-win2*.exe", "USBip-*.msi", "usbip-win2*.msi"}
)

// FindInstallersDir 按优先级定位外部安装包目录：
// 显式指定目录 → exe 同目录 installers → exe 上级目录 installers → 当前工作目录 installers。
func FindInstallersDir(explicit string) string {
	var candidates []string
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "installers"),
			filepath.Join(dir, "..", "installers"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "installers"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

// locateInstaller 在目录中按模式挑选安装包，优先 x64 架构。
func locateInstaller(dir string, patterns []string) string {
	if dir == "" {
		return ""
	}
	var matches []string
	for _, pat := range patterns {
		m, _ := filepath.Glob(filepath.Join(dir, pat))
		matches = append(matches, m...)
	}
	best := ""
	bestScore := -1
	for _, m := range matches {
		base := strings.ToLower(filepath.Base(m))
		if strings.Contains(base, "arm64") || strings.Contains(base, "aarch64") {
			continue
		}
		score := 0
		if strings.Contains(base, "x64") || strings.Contains(base, "amd64") {
			score += 2
		}
		if strings.HasSuffix(base, ".msi") {
			score++
		}
		if score > bestScore {
			best, bestScore = m, score
		}
	}
	return best
}

func installerInfo(role, label, file string) InstallerInfo {
	info := InstallerInfo{Role: role, Label: label, File: file}
	if file == "" {
		return info
	}
	if st, err := os.Stat(file); err == nil && !st.IsDir() {
		info.Exists = true
		info.Name = filepath.Base(file)
		info.Size = st.Size()
	}
	return info
}

func scanDir(dir, source string) Installers {
	return Installers{
		Dir:    dir,
		Source: source,
		Host:   installerInfo("host", "usbipd-win (服务端)", locateInstaller(dir, hostPatterns)),
		Client: installerInfo("client", "usbip-win2 (客户端)", locateInstaller(dir, clientPatterns)),
	}
}

// DiscoverInstallers 定位安装包，优先级如下：
//  1. explicitDir（--installers-dir）中有安装包 → 使用此外部目录（用于升级/替换内置版本）；
//  2. 内嵌在 exe 中的安装包 → 释放到本地缓存目录后使用（默认路径，单文件即可安装）；
//  3. 以上都不可用时兜底扫描程序目录/当前目录下的 installers。
func DiscoverInstallers(explicitDir string) Installers {
	if explicitDir != "" {
		dir := explicitDir
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		if inst := scanDir(dir, "external"); inst.Host.Exists || inst.Client.Exists {
			return inst
		}
	}
	if inst := materializeEmbedded(); inst.Host.Exists || inst.Client.Exists {
		return inst
	}
	if dir := FindInstallersDir(""); dir != "" {
		return scanDir(dir, "external")
	}
	return Installers{}
}

// ---- 内嵌安装包释放 ----

var materializeMu sync.Mutex

// EmbeddedCacheDir 返回内嵌安装包释放到本地磁盘的目录。
func EmbeddedCacheDir() string {
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "USBShare", "installers")
	}
	return filepath.Join(os.TempDir(), "USBShare-installers")
}

// materializeEmbedded 确保内嵌安装包已完整释放到本地缓存目录，并返回扫描结果。
// 已存在且大小一致的文件不会重复写入；写入采用临时文件 + 重命名，避免半截文件。
func materializeEmbedded() Installers {
	materializeMu.Lock()
	defer materializeMu.Unlock()

	srcFS := embedded.FS()
	entries, err := fs.ReadDir(srcFS, ".")
	if err != nil {
		return Installers{}
	}
	dir := EmbeddedCacheDir()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, e.Name())
		if info, err := os.Stat(dst); err == nil && info.Size() == fi.Size() {
			continue // 已释放且大小一致
		}
		if err := extractEmbeddedFile(srcFS, e.Name(), dst); err != nil {
			// 释放失败（如目录不可写）时跳过，后续按缺失处理。
			continue
		}
	}
	return scanDir(dir, "embedded")
}

func extractEmbeddedFile(srcFS fs.FS, name, dst string) error {
	src, err := srcFS.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
