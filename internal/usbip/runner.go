package usbip

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// RealRunner 通过调用本机安装的命令行工具执行 USB/IP 操作。
//
// 每次访问状态或执行操作前都会重新探测工具路径，这样在 GUI 内完成安装后
// 无需重启程序即可立即使用。
type RealRunner struct {
	mu         sync.RWMutex
	hostPath   string
	clientPath string
	status     ToolStatus
}

// NewRealRunner 创建一个真实 Runner。
func NewRealRunner() *RealRunner {
	r := &RealRunner{}
	r.refresh()
	return r
}

// refresh 重新探测工具安装状态并缓存路径。
func (r *RealRunner) refresh() ToolStatus {
	st := DetectTools()
	r.mu.Lock()
	r.hostPath = st.HostTool.Path
	r.clientPath = st.ClientTool.Path
	r.status = st
	r.mu.Unlock()
	return st
}

// Status 返回最新的工具状态（实时探测，安装/卸载工具后立即生效）。
func (r *RealRunner) Status() ToolStatus { return r.refresh() }

func (r *RealRunner) paths() (host, client string) {
	r.refresh()
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hostPath, r.clientPath
}

func (r *RealRunner) requireHost() (string, error) {
	host, _ := r.paths()
	if host == "" {
		return "", fmt.Errorf("未检测到 usbipd-win，请先安装：可在界面点击“安装服务端”，或运行 winget install usbipd")
	}
	return host, nil
}

func (r *RealRunner) requireClient() (string, error) {
	_, client := r.paths()
	if client == "" {
		return "", fmt.Errorf("未检测到 usbip-win2，请先安装：可在界面点击“安装客户端”，或运行 winget install --id vadimgrn.usbip-win2 -e")
	}
	return client, nil
}

func run(path string, args ...string) (string, error) {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscallHideWindow
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return "", fmt.Errorf("%s", msg)
		}
		return string(out), nil
	case <-time.After(30 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return "", fmt.Errorf("命令执行超时（30s）")
	}
}

func (r *RealRunner) ListLocal() ([]Device, error) {
	host, err := r.requireHost()
	if err != nil {
		return nil, err
	}
	out, err := run(host, "list")
	if err != nil {
		return nil, err
	}
	return ParseLocalList(out), nil
}

func (r *RealRunner) Bind(busid string) error {
	host, err := r.requireHost()
	if err != nil {
		return err
	}
	_, err = run(host, "bind", "--busid="+busid)
	return err
}

func (r *RealRunner) Unbind(busid string) error {
	host, err := r.requireHost()
	if err != nil {
		return err
	}
	_, err = run(host, "unbind", "--busid="+busid)
	return err
}

func (r *RealRunner) ListRemote(host string) ([]RemoteDevice, error) {
	client, err := r.requireClient()
	if err != nil {
		return nil, err
	}
	out, err := run(client, "list", "-r", host)
	if err != nil {
		return nil, err
	}
	return ParseRemoteList(out), nil
}

func (r *RealRunner) Attach(host, busid string) error {
	client, err := r.requireClient()
	if err != nil {
		return err
	}
	_, err = run(client, "attach", "-r", host, "-b", busid)
	return err
}

func (r *RealRunner) Detach(port string) error {
	client, err := r.requireClient()
	if err != nil {
		return err
	}
	_, err = run(client, "detach", "-p", port)
	return err
}

func (r *RealRunner) ListPorts() ([]Port, error) {
	client, err := r.requireClient()
	if err != nil {
		return nil, err
	}
	out, err := run(client, "port")
	if err != nil {
		return nil, err
	}
	return ParsePorts(out), nil
}
