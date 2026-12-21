package app

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func sha256File(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestDiscoverInstallersEmbedded 验证默认从 exe 内嵌数据释放安装包并可被识别。
func TestDiscoverInstallersEmbedded(t *testing.T) {
	// 重定向释放目录到临时目录，避免污染真实的 LOCALAPPDATA。
	t.Setenv("LOCALAPPDATA", t.TempDir())

	inst := DiscoverInstallers("")
	if inst.Source != "embedded" {
		t.Fatalf("Source = %q, want embedded", inst.Source)
	}
	if !inst.Host.Exists || inst.Host.Name != "usbipd-win_5.3.0_x64.msi" {
		t.Fatalf("host installer = %+v", inst.Host)
	}
	if !inst.Client.Exists || inst.Client.Name != "USBip-0.9.8.1-x64.exe" {
		t.Fatalf("client installer = %+v", inst.Client)
	}
	for _, info := range []InstallerInfo{inst.Host, inst.Client} {
		if filepath.Dir(info.File) != EmbeddedCacheDir() {
			t.Errorf("file %s not under cache dir %s", info.File, EmbeddedCacheDir())
		}
		if info.Size == 0 {
			t.Errorf("%s size = 0", info.Name)
		}
		if _, err := os.Stat(info.File); err != nil {
			t.Errorf("released file missing: %v", err)
		}
	}
	// 再次调用应复用已释放文件（幂等）。
	again := DiscoverInstallers("")
	if again.Host.File != inst.Host.File || again.Client.File != inst.Client.File {
		t.Fatalf("second call returned different files: %+v", again)
	}
	if again.Source != "embedded" {
		t.Fatalf("second call Source = %q", again.Source)
	}
}

// TestDiscoverInstallersExternalDir 验证 --installers-dir 显式指定的外部目录优先于内嵌包。
func TestDiscoverInstallersExternalDir(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("usbipd-win_9.9.9_x64.msi", "fake-msi")
	write("USBip-9.9.9-x64.exe", "fake-exe")

	inst := DiscoverInstallers(dir)
	if inst.Source != "external" {
		t.Fatalf("Source = %q, want external", inst.Source)
	}
	if inst.Dir != dir {
		t.Fatalf("Dir = %q, want %q", inst.Dir, dir)
	}
	if !inst.Host.Exists || inst.Host.Name != "usbipd-win_9.9.9_x64.msi" {
		t.Fatalf("host installer = %+v", inst.Host)
	}
	if !inst.Client.Exists || inst.Client.Name != "USBip-9.9.9-x64.exe" {
		t.Fatalf("client installer = %+v", inst.Client)
	}
}

// TestEmbeddedInstallersMatchProjectDir 确保 internal/installers/data 与项目根目录 installers/ 一致，
// 避免两处安装包不同步。
func TestEmbeddedInstallersMatchProjectDir(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	projectInstallers := filepath.Join("..", "..", "installers")
	inst := DiscoverInstallers("")
	if !inst.Host.Exists || !inst.Client.Exists {
		t.Fatalf("embedded installers missing: %+v", inst)
	}
	for _, name := range []string{inst.Host.Name, inst.Client.Name} {
		projectFile := filepath.Join(projectInstallers, name)
		if _, err := os.Stat(projectFile); err != nil {
			t.Fatalf("project installers missing %s: %v", name, err)
		}
		if got, want := sha256File(t, filepath.Join(inst.Dir, name)), sha256File(t, projectFile); got != want {
			t.Errorf("%s differs between project installers/ and embedded data; 请同步 internal/installers/data 与 installers/", name)
		}
	}
}
