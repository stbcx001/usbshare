package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/stbcx001/usbshare/internal/usbip"
	"github.com/stbcx001/usbshare/internal/web"
)

// APIResponse 统一的 API 响应包装。
type APIResponse struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
}

// BackendInfo 由具体 Runner 实现，用于向前端暴露后端类型与 USB/IP 端口。
type BackendInfo interface {
	BackendName() string
	BackendPort() int
}

// Server 是嵌入式 HTTP 服务器。
type Server struct {
	runner  usbip.Runner
	config  *Config
	backend string
	usbPort int
	mu      sync.Mutex

	// 心跳：浏览器窗口关闭后服务自动退出；刷新页面不会误触发。
	hbMu             sync.Mutex
	lastHeartbeat    time.Time
	heartbeatStarted bool
	quitTimer        *time.Timer
	onQuit           func()
	onRestart        func()

	// installers 描述随程序分发的服务端/客户端安装包。
	installers Installers
	// elevate 以管理员身份重启当前程序；为 nil 时界面不提供提权按钮。
	elevate func() error
	// version 为程序版本号，展示在界面页脚。
	version string
}

// SetQuitHandler 设置窗口关闭后的退出回调（浏览器模式使用；GUI 模式由原生窗口接管）。
func (s *Server) SetQuitHandler(fn func()) {
	s.hbMu.Lock()
	s.onQuit = fn
	s.hbMu.Unlock()
}

// SetRestartHandler 设置“以管理员身份重启”成功后关闭当前实例的回调。
func (s *Server) SetRestartHandler(fn func()) {
	s.hbMu.Lock()
	s.onRestart = fn
	s.hbMu.Unlock()
}

// SetInstallers 设置安装包信息。
func (s *Server) SetInstallers(i Installers) {
	s.installers = i
}

// SetElevateHandler 设置“以管理员身份重启”的执行函数。
func (s *Server) SetElevateHandler(fn func() error) {
	s.elevate = fn
}

// SetVersion 设置展示用版本号。
func (s *Server) SetVersion(v string) {
	s.version = v
}

// touchHeartbeat 收到前端心跳，若有待执行的退出计划则取消（应对刷新页面）。
func (s *Server) touchHeartbeat() {
	s.hbMu.Lock()
	defer s.hbMu.Unlock()
	s.lastHeartbeat = time.Now()
	s.heartbeatStarted = true
	if s.quitTimer != nil {
		s.quitTimer.Stop()
		s.quitTimer = nil
	}
}

// scheduleQuit 安排延迟退出；期间若收到心跳则取消。
func (s *Server) scheduleQuit(delay time.Duration) {
	s.hbMu.Lock()
	defer s.hbMu.Unlock()
	if s.quitTimer != nil {
		s.quitTimer.Stop()
	}
	s.quitTimer = time.AfterFunc(delay, func() {
		s.hbMu.Lock()
		fn := s.onQuit
		s.hbMu.Unlock()
		if fn != nil {
			fn()
		}
	})
}

// HeartbeatLost 判断是否心跳超时（页面已关闭）。仅在收到过至少一次心跳后才生效。
func (s *Server) HeartbeatLost(timeout time.Duration) bool {
	s.hbMu.Lock()
	defer s.hbMu.Unlock()
	if !s.heartbeatStarted {
		return false
	}
	return time.Since(s.lastHeartbeat) > timeout
}

// NewServer 创建服务器。
func NewServer(runner usbip.Runner, config *Config) *Server {
	s := &Server{runner: runner, config: config, backend: "usbipd", usbPort: 3240}
	if bi, ok := runner.(BackendInfo); ok {
		s.backend = bi.BackendName()
		if p := bi.BackendPort(); p > 0 {
			s.usbPort = p
		}
	}
	return s
}

func writeJSON(w http.ResponseWriter, code int, resp APIResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(resp)
}

func ok(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, APIResponse{OK: true, Data: data})
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, APIResponse{OK: false, Error: err.Error()})
}

func decodeBody(r *http.Request, dst interface{}) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	return json.Unmarshal(body, dst)
}

// Handler 返回配置好的 http.Handler。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 静态资源与首页
	staticFS := http.FileServer(http.FS(web.StaticFS()))
	mux.Handle("/static/", staticFS)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(web.IndexHTML())
	})

	// ---- API 路由 ----
	mux.HandleFunc("/api/status", s.withMethod(http.MethodGet, s.handleStatus))
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/devices", s.withMethod(http.MethodGet, s.handleDevices))
	mux.HandleFunc("/api/share", s.withMethod(http.MethodPost, s.handleShare))
	mux.HandleFunc("/api/unshare", s.withMethod(http.MethodPost, s.handleUnshare))
	mux.HandleFunc("/api/remote", s.withMethod(http.MethodGet, s.handleRemote))
	mux.HandleFunc("/api/attach", s.withMethod(http.MethodPost, s.handleAttach))
	mux.HandleFunc("/api/detach", s.withMethod(http.MethodPost, s.handleDetach))
	mux.HandleFunc("/api/ports", s.withMethod(http.MethodGet, s.handlePorts))
	mux.HandleFunc("/api/hostinfo", s.withMethod(http.MethodGet, s.handleHostInfo))
	mux.HandleFunc("/api/heartbeat", s.withMethod(http.MethodPost, s.handleHeartbeat))
	mux.HandleFunc("/api/quit", s.withMethod(http.MethodPost, s.handleQuit))

	// 一体化 GUI 的安装与提权
	mux.HandleFunc("/api/install", s.withMethod(http.MethodPost, s.handleInstall))
	mux.HandleFunc("/api/restart-admin", s.withMethod(http.MethodPost, s.handleRestartAdmin))

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withMethod(method string, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			fail(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
			return
		}
		fn(w, r)
	}
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	s.touchHeartbeat()
	ok(w, map[string]bool{"alive": true})
}

func (s *Server) handleQuit(w http.ResponseWriter, r *http.Request) {
	// 延迟 1.2 秒退出：若只是刷新页面，新页面的心跳会取消这次退出。
	s.scheduleQuit(1200 * time.Millisecond)
	ok(w, map[string]bool{"closing": true})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := s.runner.Status()
	data := map[string]interface{}{
		"tools":      st,
		"config":     s.config,
		"backend":    s.backend,
		"usbPort":    s.usbPort,
		"installers": s.installers,
		"version":    s.version,
		"mock":       s.runner != nil && strings.Contains(fmt.Sprintf("%T", s.runner), "MockRunner"),
	}
	ok(w, data)
}

// handleInstall 使用随程序分发的安装包安装服务端或客户端工具。
// 安装以管理员身份启动（触发 UAC），同步等待安装程序退出后返回结果。
func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
		return
	}
	var info InstallerInfo
	switch req.Role {
	case "host":
		info = s.installers.Host
	case "client":
		info = s.installers.Client
	default:
		fail(w, http.StatusBadRequest, fmt.Errorf("未知的安装目标: %q", req.Role))
		return
	}
	if !info.Exists {
		if s.installers.Dir == "" {
			fail(w, http.StatusNotFound, fmt.Errorf("未找到安装包目录 installers（应位于程序目录下）"))
		} else {
			fail(w, http.StatusNotFound, fmt.Errorf("在 %s 中未找到 %s 安装包", s.installers.Dir, info.Label))
		}
		return
	}
	code, err := runInstallerElevated(info.File)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	if code != 0 && code != 3010 && code != 1641 {
		fail(w, http.StatusInternalServerError, fmt.Errorf("安装程序已退出（代码 %d），安装未完成或已取消", code))
		return
	}
	ok(w, map[string]interface{}{
		"role":     req.Role,
		"exitCode": code,
		"message":  "安装程序已完成",
	})
}

// handleRestartAdmin 以管理员身份重新启动当前程序：触发 UAC，成功后退出当前实例。
func (s *Server) handleRestartAdmin(w http.ResponseWriter, r *http.Request) {
	if s.runner.Status().IsAdmin {
		ok(w, map[string]string{"message": "当前已是管理员权限，无需重启"})
		return
	}
	if s.elevate == nil {
		fail(w, http.StatusNotImplemented, fmt.Errorf("当前运行方式不支持自动提权重启"))
		return
	}
	if err := s.elevate(); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, map[string]string{"message": "正在以管理员身份重启"})
	// 留出时间把响应写回页面，再关闭当前实例。
	s.hbMu.Lock()
	fn := s.onRestart
	if fn == nil {
		fn = s.onQuit
	}
	s.hbMu.Unlock()
	if fn != nil {
		time.AfterFunc(700*time.Millisecond, fn)
	}
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ok(w, s.config)
	case http.MethodPost:
		var c Config
		if err := decodeBody(r, &c); err != nil {
			fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
			return
		}
		s.mu.Lock()
		if c.LastHost != "" {
			s.config.LastHost = c.LastHost
		}
		if c.Port > 0 && c.Port <= 65535 {
			s.config.Port = c.Port
		}
		if c.AutoRefreshSec > 0 {
			s.config.AutoRefreshSec = c.AutoRefreshSec
		}
		s.config.OpenBrowser = c.OpenBrowser
		err := s.config.Save()
		s.mu.Unlock()
		if err != nil {
			fail(w, http.StatusInternalServerError, fmt.Errorf("保存配置失败: %w", err))
			return
		}
		ok(w, s.config)
	default:
		fail(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.runner.ListLocal()
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, devices)
}

type busidRequest struct {
	BusID string `json:"busid"`
}

func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	var req busidRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
		return
	}
	if req.BusID == "" {
		fail(w, http.StatusBadRequest, fmt.Errorf("busid 不能为空"))
		return
	}
	if err := s.runner.Bind(req.BusID); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, map[string]string{"busid": req.BusID, "message": "已共享"})
}

func (s *Server) handleUnshare(w http.ResponseWriter, r *http.Request) {
	var req busidRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
		return
	}
	if req.BusID == "" {
		fail(w, http.StatusBadRequest, fmt.Errorf("busid 不能为空"))
		return
	}
	if err := s.runner.Unbind(req.BusID); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, map[string]string{"busid": req.BusID, "message": "已取消共享"})
}

func (s *Server) handleRemote(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	if host == "" {
		host = s.config.LastHost
	}
	if host == "" {
		fail(w, http.StatusBadRequest, fmt.Errorf("请输入主机地址"))
		return
	}
	devices, err := s.runner.ListRemote(host)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.config.LastHost = host
	_ = s.config.Save()
	s.mu.Unlock()
	ok(w, devices)
}

type attachRequest struct {
	Host  string `json:"host"`
	BusID string `json:"busid"`
}

func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	var req attachRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
		return
	}
	if req.Host == "" || req.BusID == "" {
		fail(w, http.StatusBadRequest, fmt.Errorf("host 与 busid 不能为空"))
		return
	}
	if err := s.runner.Attach(req.Host, req.BusID); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, map[string]string{"host": req.Host, "busid": req.BusID, "message": "已附加"})
}

type detachRequest struct {
	Port string `json:"port"`
}

func (s *Server) handleDetach(w http.ResponseWriter, r *http.Request) {
	var req detachRequest
	if err := decodeBody(r, &req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("请求格式错误: %w", err))
		return
	}
	if req.Port == "" {
		fail(w, http.StatusBadRequest, fmt.Errorf("port 不能为空"))
		return
	}
	if err := s.runner.Detach(req.Port); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, map[string]string{"port": req.Port, "message": "已分离"})
}

func (s *Server) handlePorts(w http.ResponseWriter, r *http.Request) {
	ports, err := s.runner.ListPorts()
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	ok(w, ports)
}

// handleHostInfo 返回本机可用于客户端连接的主机地址（IPv4 与 IPv6），方便在客户端填写主机地址。
func (s *Server) handleHostInfo(w http.ResponseWriter, r *http.Request) {
	type ifaceInfo struct {
		Name   string `json:"name"`
		IP     string `json:"ip"`
		Family string `json:"family"` // ipv4 或 ipv6
	}
	var result []ifaceInfo
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
					continue
				}
				if ip4 := ip.To4(); ip4 != nil {
					result = append(result, ifaceInfo{Name: iface.Name, IP: ip4.String(), Family: "ipv4"})
					continue
				}
				// IPv6：只列出可用于跨机连接的地址（全局单播，含 ULA fc00::/7）；
				// 链路本地 fe80:: 依赖本机接口（%zone），不适合展示给对端。
				if ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast() {
					result = append(result, ifaceInfo{Name: iface.Name, IP: ip.String(), Family: "ipv6"})
				}
			}
		}
	}
	// IPv4 排在前面，界面显示更稳定。
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Family == "ipv4" && result[j].Family != "ipv4"
	})
	ok(w, result)
}
