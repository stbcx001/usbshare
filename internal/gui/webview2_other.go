//go:build !windows

// Package gui 的占位实现：WebView2 仅在 Windows 上可用。
package gui

import (
	"errors"
	"fmt"
)

// Options 描述主窗口的配置。
type Options struct {
	Title     string
	URL       string
	Width     uint
	Height    uint
	MinWidth  uint
	MinHeight uint
	Debug     bool
	DataPath  string
	IconID    uint
}

// RuntimeVersion 在非 Windows 平台恒为空。
func RuntimeVersion() string { return "" }

// DefaultDataPath 在非 Windows 平台恒为空。
func DefaultDataPath() string { return "" }

// Run 在非 Windows 平台直接返回错误。
func Run(opts Options, quit <-chan struct{}) error {
	return errors.New("WebView2 GUI 仅支持 Windows")
}

// MessageBox 在非 Windows 平台输出到标准输出。
func MessageBox(title, text string) {
	fmt.Printf("[%s] %s\n", title, text)
}
