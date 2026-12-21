package app

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config 保存用户配置，位于可执行文件同目录的 config.json。
type Config struct {
	LastHost       string `json:"lastHost"`
	Port           int    `json:"port"`
	OpenBrowser    bool   `json:"openBrowser"`
	AutoRefreshSec int    `json:"autoRefreshSec"`
	// Backend: "usbipd" (默认, usbipd-win) 或 "cpp" (usbipdcpp/libusb_server)。
	Backend string `json:"backend"`
	// CppServerPath: libusb_server.exe 路径（backend=cpp 时可选，留空自动探测）。
	CppServerPath string `json:"cppServerPath"`
}

func DefaultConfig() *Config {
	return &Config{
		LastHost:       "",
		Port:           0, // 0 表示由系统自动选择本地端口
		OpenBrowser:    true,
		AutoRefreshSec: 10,
		Backend:        "usbipd",
	}
}

func configPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}

func LoadConfig() *Config {
	c := DefaultConfig()
	data, err := os.ReadFile(configPath())
	if err != nil {
		return c
	}
	if err := json.Unmarshal(data, c); err != nil {
		return DefaultConfig()
	}
	if c.Port < 0 || c.Port > 65535 {
		c.Port = 0
	}
	if c.AutoRefreshSec <= 0 {
		c.AutoRefreshSec = 10
	}
	if c.Backend != "cpp" && c.Backend != "usbipd" {
		c.Backend = "usbipd"
	}
	return c
}

func (c *Config) Save() error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0644)
}
