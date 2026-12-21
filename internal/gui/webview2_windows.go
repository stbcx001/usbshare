//go:build windows

// Package gui 提供基于 Microsoft Edge WebView2 的原生窗口封装。
//
// 底层使用纯 Go 实现的 go-webview2（不依赖 CGO）；WebView2Loader.dll 已内嵌在
// 依赖库中并在需要时从内存加载，因此最终产物是单个 exe，无需附带任何 DLL。
package gui

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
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
	// IconID 为 exe 资源中的图标 ID，0 表示使用系统默认图标。
	IconID uint
}

// RuntimeVersion 返回本机已安装的 WebView2 Runtime 版本，未安装时返回空串。
func RuntimeVersion() string {
	v, err := webviewloader.GetInstalledVersion()
	if err != nil {
		return ""
	}
	return v
}

// DefaultDataPath 返回 WebView2 用户数据目录（%LOCALAPPDATA%\USBShare\WebView2）。
func DefaultDataPath() string {
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "USBShare", "WebView2")
	}
	if cache, err := os.UserCacheDir(); err == nil {
		return filepath.Join(cache, "USBShare", "WebView2")
	}
	return ""
}

// Run 创建 WebView2 原生窗口并加载 URL，阻塞直到窗口被关闭。
//
// quit 非 nil 时，收到信号后会在 UI 线程上关闭窗口，使 Run 返回。
// 返回 error 表示窗口未能创建（例如系统缺少 WebView2 Runtime）。
func Run(opts Options, quit <-chan struct{}) error {
	if opts.Width == 0 {
		opts.Width = 1360
	}
	if opts.Height == 0 {
		opts.Height = 900
	}
	if RuntimeVersion() == "" {
		return errors.New("未检测到 Microsoft Edge WebView2 Runtime")
	}

	dataPath := opts.DataPath
	if dataPath == "" {
		dataPath = DefaultDataPath()
	}
	if dataPath != "" {
		_ = os.MkdirAll(dataPath, 0o755)
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     opts.Debug,
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  opts.Title,
			Width:  opts.Width,
			Height: opts.Height,
			IconId: opts.IconID,
			Center: true,
		},
	})
	if w == nil {
		return errors.New("WebView2 窗口创建失败（WebView2 Runtime 初始化异常）")
	}

	if opts.MinWidth > 0 && opts.MinHeight > 0 {
		w.SetSize(int(opts.MinWidth), int(opts.MinHeight), webview2.HintMin)
	}

	if quit != nil {
		go func() {
			if _, ok := <-quit; !ok {
				return
			}
			// 在 UI 线程上销毁窗口：Destroy 会投递 WM_CLOSE，消息循环随之退出。
			w.Dispatch(func() {
				w.Destroy()
			})
		}()
	}

	w.Navigate(opts.URL)
	w.Run()
	return nil
}

// MessageBox 显示原生消息提示框（用于 GUI 无法启动时的兜底提示）。
func MessageBox(title, text string) {
	titlePtr, _ := windows.UTF16PtrFromString(title)
	textPtr, _ := windows.UTF16PtrFromString(text)
	modUser32 := windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW := modUser32.NewProc("MessageBoxW")
	const mbIconError = 0x00000010
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), mbIconError)
}
