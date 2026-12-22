// usbshare 是 usbipd-win / usbip-win2 的一体式桌面应用。
//
// 单个可执行文件同时提供服务端（共享本机 USB 设备）与客户端（附加远端设备）能力。
// 界面通过 WebView2 原生窗口呈现（纯 Go 实现，不依赖 CGO，也不依赖系统浏览器）；
// 随程序分发的 installers 目录包含服务端与客户端安装包，可在界面内一键安装。
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/stbcx001/usbshare/internal/app"
	"github.com/stbcx001/usbshare/internal/cppRunner"
	"github.com/stbcx001/usbshare/internal/gui"
	"github.com/stbcx001/usbshare/internal/usbip"
)

var (
	version = "2.0.1"
	commit  = "none"
)

// initLog 把日志写入 exe 同目录的 usbshare.log（不可写时回退系统临时目录）。
func initLog() (io.Closer, error) {
	var path string
	if exe, err := os.Executable(); err == nil {
		path = filepath.Join(filepath.Dir(exe), "usbshare.log")
	}
	if path == "" || !writable(path) {
		path = filepath.Join(os.TempDir(), "usbshare.log")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	log.SetOutput(f)
	return f, nil
}

func writable(path string) bool {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func main() {
	mock := flag.Bool("mock", false, "使用模拟数据运行（用于无 USB/IP 环境演示）")
	noGUI := flag.Bool("no-gui", false, "不创建 WebView2 窗口，仅启动本地 HTTP 服务")
	useBrowser := flag.Bool("browser", false, "用浏览器应用模式打开界面（不使用 WebView2 窗口）")
	port := flag.Int("port", 0, "管理界面监听端口（0 表示自动选择）")
	backend := flag.String("backend", "", "服务端后端: usbipd (默认) 或 cpp (usbipdcpp)")
	cppPath := flag.String("cpp-path", "", "libusb_server.exe 路径（backend=cpp）")
	installersDir := flag.String("installers-dir", "", "外部安装包目录（可选；指定后优先于内嵌在 exe 中的安装包）")
	debug := flag.Bool("debug", false, "开启 WebView2 开发者工具")
	startTab := flag.String("tab", "", "启动时显示的页签: server / client / guide")
	showVersion := flag.Bool("version", false, "显示版本信息")
	flag.Parse()

	if *showVersion {
		fmt.Printf("usbshare %s (%s)\n", version, commit)
		return
	}

	if logFile, err := initLog(); err == nil {
		defer logFile.Close()
	}

	config := app.LoadConfig()
	if *port > 0 {
		config.Port = *port
	}
	if *backend != "" {
		config.Backend = *backend
	}
	if *cppPath != "" {
		config.CppServerPath = *cppPath
	}

	var runner usbip.Runner
	var cpp *cppRunner.CppRunner
	if *mock {
		runner = usbip.NewMockRunner()
		log.Printf("运行模式：MOCK（模拟数据）")
	} else if config.Backend == "cpp" {
		cpp = cppRunner.NewCppRunner(config.CppServerPath)
		runner = cpp
		log.Printf("运行模式：REAL（usbipdcpp 后端）")
	} else {
		runner = usbip.NewRealRunner()
		log.Printf("运行模式：REAL（usbipd-win 后端）")
	}

	srv := app.NewServer(runner, config)
	srv.SetVersion(version)
	srv.SetInstallers(app.DiscoverInstallers(*installersDir))
	srv.SetElevateHandler(app.ElevatedRestart)

	// 监听本机回环地址；指定端口被占用时回退到系统自动分配。
	addr := fmt.Sprintf("127.0.0.1:%d", config.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil && config.Port != 0 {
		log.Printf("端口 %d 不可用（%v），改用自动端口", config.Port, err)
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		log.Printf("无法监听 %s: %v", addr, err)
		gui.MessageBox("USBShare", fmt.Sprintf("无法启动本地服务：\n%v", err))
		os.Exit(1)
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
	if *startTab != "" {
		url += "#" + *startTab
	}
	httpServer := &http.Server{Handler: srv.Handler()}

	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 服务异常: %v", err)
		}
	}()

	// 统一退出通道：OS 信号、界面关闭请求都会走这里。
	quitCh := make(chan struct{}, 1)
	requestQuit := func() {
		select {
		case quitCh <- struct{}{}:
		default:
		}
	}
	srv.SetRestartHandler(requestQuit)

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			log.Println("正在关闭服务...")
			// 关闭本地 HTTP 服务；加超时保护，避免极少数情况下 Close 阻塞导致进程无法退出。
			closed := make(chan struct{})
			go func() {
				_ = httpServer.Close()
				close(closed)
			}()
			select {
			case <-closed:
				log.Println("HTTP 服务已关闭")
			case <-time.After(3 * time.Second):
				log.Println("关闭 HTTP 服务超时，继续退出")
			}
			// 停止 libusb_server 长进程，避免残留占用 USB 设备。
			if cpp != nil {
				if err := cpp.StopServer(); err != nil {
					log.Printf("停止 libusb_server 失败: %v", err)
				}
			}
			log.Println("清理完成")
		})
	}

	backendDesc := map[string]string{"cpp": "usbipdcpp (端口 53240)", "usbipd": "usbipd-win (端口 3240)"}[config.Backend]
	log.Printf("usbshare %s 已启动: %s（后端: %s，mock=%v）", version, url, backendDesc, *mock)
	fmt.Printf("usbshare %s 已启动\n访问地址: %s\n服务端后端: %s\n", version, url, backendDesc)

	// 默认走 WebView2 原生窗口；窗口关闭（或收到退出请求）后程序退出。
	if !*noGUI && !*useBrowser {
		err := gui.Run(gui.Options{
			Title:     "USBShare - USB 远程共享管理",
			URL:       url,
			Width:     1360,
			Height:    900,
			MinWidth:  1024,
			MinHeight: 700,
			Debug:     *debug,
			IconID:    2, // 资源 ID 1 为 manifest，2 为图标组（见 assets/app.manifest 与 rsrc）
		}, quitCh)
		if err == nil {
			cleanup()
			return
		}
		// WebView2 不可用时回退到浏览器模式，保证界面始终可用。
		log.Printf("WebView2 窗口启动失败: %v，回退到浏览器模式", err)
		gui.MessageBox("USBShare", fmt.Sprintf("WebView2 窗口无法启动：\n%v\n\n将改用浏览器打开界面。\n安装 Microsoft Edge WebView2 Runtime 后可恢复原生窗口。", err))
		*useBrowser = true
	}

	// 浏览器应用模式 / 纯 HTTP 模式：页面信号（关闭窗口、心跳丢失）才允许结束程序。
	srv.SetQuitHandler(requestQuit)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		select {
		case <-sigCh:
		case <-quitCh:
		}
		cleanup()
	}()

	if *useBrowser && config.OpenBrowser {
		if err := app.OpenAppWindow(url); err != nil {
			log.Printf("打开浏览器窗口失败: %v，请手动访问 %s", err, url)
		}
		// 心跳兜底：若前端未能发出 quit（如浏览器崩溃），心跳停止 6 秒后退出。
		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				if srv.HeartbeatLost(6 * time.Second) {
					log.Println("心跳丢失，关闭服务")
					requestQuit()
					return
				}
			}
		}()
	}
	<-done
	log.Println("主程序退出")
}
