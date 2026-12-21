// Package cppRunner 封装 usbipdcpp 的 libusb_server.exe 长进程。
//
// 与 usbipd-win 的一次性命令不同，libusb_server 是交互式 REPL：
// 启动后持续运行，通过 stdin 发送 l/b/u/d/s/q，绑定状态保存在进程内存中。
// 因此本 Runner 维护一个长进程，用后台 goroutine 读 stdout，命令输出以"静默超时"判定结束。
package cppRunner

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/stbcx001/usbshare/internal/usbip"
)

const (
	defaultExe     = "libusb_server.exe"
	commandTimeout = 4 * time.Second
	quietThreshold = 700 * time.Millisecond // 输出静默这么久即认为命令结束（实测 4 个设备需 500ms+）
)

// CppRunner 实现 usbip.Runner，服务端由 libusb_server.exe 提供，客户端复用 usbip-win2。
type CppRunner struct {
	exePath    string
	clientPath string

	mu      sync.Mutex // 串行化所有命令（REPL 不支持并发）
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	lineCh  chan string
	stopCh  chan struct{}
	started bool
	status  usbip.ToolStatus
	// 设备缓存：libusb_server 绑定设备后会将其从 l 列表移除，
	// 缓存保证已共享设备仍显示在界面上（标记为 Shared）。
	knownDevices map[string]usbip.Device
}

// NewCppRunner 创建 Runner。exePath 为空时自动探测 libusb_server.exe。
func NewCppRunner(exePath string) *CppRunner {
	st := usbip.DetectTools()
	if exePath == "" {
		exePath = detectLibusbServer(st.HostTool.Path)
	}
	// 客户端工具名在两种后端中一致，直接沿用探测结果。
	return &CppRunner{
		exePath:      exePath,
		clientPath:   st.ClientTool.Path,
		knownDevices: map[string]usbip.Device{},
		status: usbip.ToolStatus{
			HostTool: usbip.ToolInfo{
				Name:      "usbipdcpp (服务端)",
				Role:      "host",
				Installed: exePath != "",
				Path:      exePath,
				Version:   "1.1.1",
			},
			ClientTool: st.ClientTool,
			IsAdmin:    st.IsAdmin,
		},
	}
}

// detectLibusbServer 在本机常见位置寻找 libusb_server.exe。
func detectLibusbServer(hostPath string) string {
	candidates := []string{
		defaultExe,
		`C:\Program Files\usbipdcpp\bin\libusb_server.exe`,
		`C:\usbipdcpp\bin\libusb_server.exe`,
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// BackendName 返回后端标识，供 GUI 状态接口使用。
func (r *CppRunner) BackendName() string { return "cpp" }

// BackendPort 返回 USB/IP 服务端口（libusb_server 固定 53240）。
func (r *CppRunner) BackendPort() int { return 53240 }

func (r *CppRunner) Status() usbip.ToolStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.status
	st.HostTool.Service = map[bool]string{true: "运行中", false: "未运行"}[r.started]
	// 客户端工具可能在界面内安装，实时刷新其状态。
	cur := usbip.DetectTools()
	st.ClientTool = cur.ClientTool
	st.IsAdmin = cur.IsAdmin
	if cur.ClientTool.Path != "" {
		r.clientPath = cur.ClientTool.Path
	}
	return st
}

// clientPathOrDetect 返回客户端工具路径；尚未安装时尝试重新探测。
func (r *CppRunner) clientPathOrDetect() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.clientPath == "" {
		if p := usbip.DetectTools().ClientTool.Path; p != "" {
			r.clientPath = p
		}
	}
	return r.clientPath
}

// ServerRunning 返回 libusb_server 进程是否在运行。
func (r *CppRunner) ServerRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.started
}

// StartServer 启动 libusb_server.exe 长进程。已运行则幂等返回。
func (r *CppRunner) StartServer() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return nil
	}
	if r.exePath == "" {
		return errors.New("未找到 libusb_server.exe，请确认 usbipdcpp 已解压并在设置中指定路径")
	}
	cmd := exec.Command(r.exePath)
	cmd.SysProcAttr = &syscallHideWindow
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 libusb_server 失败: %w", err)
	}
	r.cmd = cmd
	r.stdin = stdin
	r.lineCh = make(chan string, 512)
	r.stopCh = make(chan struct{})
	r.started = true

	// 后台持续读输出，命令与日志都进同一个 channel。
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			select {
			case r.lineCh <- line:
			default: // 防止无人读取时 channel 撑爆
			}
		}
		close(r.stopCh)
	}()
	// 启动后先消费初始日志（Listening 等），避免污染第一条命令输出。
	time.Sleep(150 * time.Millisecond)
	r.drainLines()
	return nil
}

// StopServer 通过 q 命令优雅关闭，失败则强杀。
func (r *CppRunner) StopServer() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		return nil
	}
	_, _ = io.WriteString(r.stdin, "q\n")
	done := make(chan struct{})
	go func() {
		_ = r.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		if r.cmd.Process != nil {
			_ = r.cmd.Process.Kill()
		}
	}
	r.started = false
	r.cmd = nil
	r.stdin = nil
	r.knownDevices = map[string]usbip.Device{}
	return nil
}

// drainLines 清空 channel 中的残留输出。
func (r *CppRunner) drainLines() {
	for {
		select {
		case <-r.lineCh:
		default:
			return
		}
	}
}

// command 向 REPL 发送一条命令，收集输出直到静默或超时。
// 调用方必须持有 r.mu。
func (r *CppRunner) command(cmd string) (string, error) {
	if !r.started || r.stdin == nil {
		return "", errors.New("libusb_server 未运行，请先启动服务端")
	}
	r.drainLines()
	if _, err := io.WriteString(r.stdin, cmd+"\n"); err != nil {
		return "", fmt.Errorf("发送命令失败: %w", err)
	}
	var lines []string
	quiet := time.NewTimer(quietThreshold)
	total := time.NewTimer(commandTimeout)
	defer quiet.Stop()
	defer total.Stop()
	for {
		select {
		case line := <-r.lineCh:
			lines = append(lines, line)
			if !quiet.Stop() {
				select {
				case <-quiet.C:
				default:
				}
			}
			quiet.Reset(quietThreshold)
		case <-quiet.C:
			return strings.Join(lines, "\n"), nil
		case <-total.C:
			return strings.Join(lines, "\n"), nil
		case <-r.stopCh:
			return strings.Join(lines, "\n"), errors.New("libusb_server 进程已退出")
		}
	}
}

// withServer 确保服务端已启动，然后执行命令。
func (r *CppRunner) withServer(cmd string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		if r.exePath == "" {
			return "", errors.New("未找到 libusb_server.exe")
		}
		// 复用 StartServer 的逻辑，但此处已持锁，直接内联启动。
		if err := r.startLocked(); err != nil {
			return "", err
		}
	}
	return r.command(cmd)
}

// startLocked 是 StartServer 的无锁版本，供已持锁时调用。
func (r *CppRunner) startLocked() error {
	cmd := exec.Command(r.exePath)
	cmd.SysProcAttr = &syscallHideWindow
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 libusb_server 失败: %w", err)
	}
	r.cmd = cmd
	r.stdin = stdin
	r.lineCh = make(chan string, 512)
	r.stopCh = make(chan struct{})
	r.started = true
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			select {
			case r.lineCh <- line:
			default:
			}
		}
		close(r.stopCh)
	}()
	time.Sleep(150 * time.Millisecond)
	r.drainLines()
	return nil
}

func (r *CppRunner) ListLocal() ([]usbip.Device, error) {
	out, err := r.withServer("l")
	if err != nil {
		return nil, err
	}

	// 查询已绑定设备（d 命令）。
	bound := map[string]bool{}
	if boundOut, e := r.withServer("d"); e == nil {
		bound = ParseBoundList(boundOut)
	}

	// 合并策略：
	//  - l 中出现的设备：更新缓存，若已绑定则标记 Shared。
	//  - l 中消失但已绑定的设备：从缓存取出，标记 Shared（libusb_server 绑定后会从 l 移除）。
	seenInList := map[string]bool{}
	for _, d := range ParseLocalList(out) {
		seenInList[d.BusID] = true
		if bound[d.BusID] {
			d.State = "Shared"
			d.Shared = true
		}
		r.knownDevices[d.BusID] = d
	}
	// 注意：只标记缓存中已存在设备的状态，不新增条目。
	// 这样避免 d 命令输出解析异常时引入错误的设备名。
	for busid, d := range r.knownDevices {
		if bound[busid] {
			d.State = "Shared"
			d.Shared = true
		} else if _, stillInList := r.knownDevices[busid]; stillInList && !seenInList[busid] {
			// 不在 l 列表且未绑定 = 已解绑或已拔出，标记未共享。
			d.State = "Not shared"
			d.Shared = false
		}
		r.knownDevices[busid] = d
	}

	// 按 busid 排序输出，保证界面稳定。
	result := make([]usbip.Device, 0, len(r.knownDevices))
	for _, d := range r.knownDevices {
		result = append(result, d)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].BusID < result[j].BusID })
	return result, nil
}

func (r *CppRunner) Bind(busid string) error {
	out, err := r.withServer("b " + busid)
	if err != nil {
		return err
	}
	if out != "" && (strings.Contains(out, "Failed") || strings.Contains(out, "失败") || strings.Contains(out, "error")) {
		return fmt.Errorf("绑定失败: %s", strings.TrimSpace(out))
	}
	return nil
}

func (r *CppRunner) Unbind(busid string) error {
	out, err := r.withServer("u " + busid)
	if err != nil {
		return err
	}
	if out != "" && (strings.Contains(out, "Failed") || strings.Contains(out, "失败") || strings.Contains(out, "error")) {
		return fmt.Errorf("解绑失败: %s", strings.TrimSpace(out))
	}
	return nil
}

func (r *CppRunner) ListRemote(host string) ([]usbip.RemoteDevice, error) {
	client := r.clientPathOrDetect()
	if client == "" {
		return nil, errors.New("未检测到 usbip-win2 客户端，请安装后重试")
	}
	out, err := runClient(client, "list", "-r", host)
	if err != nil {
		return nil, err
	}
	return usbip.ParseRemoteList(out), nil
}

func (r *CppRunner) Attach(host, busid string) error {
	client := r.clientPathOrDetect()
	if client == "" {
		return errors.New("未检测到 usbip-win2 客户端")
	}
	_, err := runClient(client, "attach", "-r", host, "-b", busid)
	return err
}

func (r *CppRunner) Detach(port string) error {
	client := r.clientPathOrDetect()
	if client == "" {
		return errors.New("未检测到 usbip-win2 客户端")
	}
	_, err := runClient(client, "detach", "-p", port)
	return err
}

func (r *CppRunner) ListPorts() ([]usbip.Port, error) {
	client := r.clientPathOrDetect()
	if client == "" {
		return nil, errors.New("未检测到 usbip-win2 客户端")
	}
	out, err := runClient(client, "port")
	if err != nil {
		return nil, err
	}
	return usbip.ParsePorts(out), nil
}
