package usbip

import (
	"fmt"
	"sync"
	"time"
)

// MockRunner 提供模拟数据，用于在没有安装 USB/IP 工具的机器上验证 GUI 与 API。
// 通过 --mock 启动参数启用。
type MockRunner struct {
	mu      sync.Mutex
	devices []Device
	ports   []Port
	host    string
}

// NewMockRunner 创建带预设数据的 mock Runner。
func NewMockRunner() *MockRunner {
	return &MockRunner{
		devices: []Device{
			{BusID: "1-1", VendorID: "046d", ProductID: "c52b", Name: "Logitech USB Receiver", State: "Not shared"},
			{BusID: "2-4", VendorID: "0529", ProductID: "0620", Name: "SafeNet Aladdin Token (加密狗)", State: "Not shared"},
			{BusID: "3-2", VendorID: "0781", ProductID: "5571", Name: "SanDisk Ultra", State: "Shared", Shared: true},
			{BusID: "4-1", VendorID: "0403", ProductID: "6001", Name: "USB Serial Port", State: "Not shared"},
		},
	}
}

func (m *MockRunner) Status() ToolStatus {
	return ToolStatus{
		HostTool: ToolInfo{
			Name: "usbipd-win (服务端)", Role: "host", Installed: true,
			Path: "C:\\Program Files\\usbipd-win\\usbipd.exe", Version: "5.3.0", Service: "运行中",
		},
		ClientTool: ToolInfo{
			Name: "usbip-win2 (客户端)", Role: "client", Installed: true,
			Path: "C:\\Program Files\\USBip\\usbip.exe", Version: "0.9.8.1",
		},
		IsAdmin: true,
	}
}

func (m *MockRunner) ListLocal() ([]Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Device(nil), m.devices...), nil
}

func (m *MockRunner) Bind(busid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.devices {
		if m.devices[i].BusID == busid {
			m.devices[i].State = "Shared"
			m.devices[i].Shared = true
			m.devices[i].Attached = false
			return nil
		}
	}
	return fmt.Errorf("设备不存在: %s", busid)
}

func (m *MockRunner) Unbind(busid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.devices {
		if m.devices[i].BusID == busid {
			m.devices[i].State = "Not shared"
			m.devices[i].Shared = false
			return nil
		}
	}
	return fmt.Errorf("设备不存在: %s", busid)
}

func (m *MockRunner) ListRemote(host string) ([]RemoteDevice, error) {
	m.mu.Lock()
	m.host = host
	m.mu.Unlock()
	if host == "" {
		return nil, fmt.Errorf("主机地址不能为空")
	}
	return []RemoteDevice{
		{BusID: "2-4", VendorID: "0529", ProductID: "0620", Name: "SafeNet Aladdin Token (加密狗)", Path: "/sys/devices/pci0000:00/usb2/2-4"},
		{BusID: "3-2", VendorID: "0781", ProductID: "5571", Name: "SanDisk Ultra", Path: "/sys/devices/pci0000:00/usb3/3-2"},
		{BusID: "5-1", VendorID: "0403", ProductID: "6001", Name: "USB Serial Port", Path: "/sys/devices/pci0000:00/usb5/5-1"},
	}, nil
}

func (m *MockRunner) Attach(host, busid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	names := map[string]string{
		"2-4": "SafeNet Aladdin Token (加密狗)",
		"3-2": "SanDisk Ultra",
		"5-1": "USB Serial Port",
	}
	name := names[busid]
	if name == "" {
		name = "unknown device"
	}
	for _, p := range m.ports {
		if p.BusID == busid && p.Remote == host {
			return fmt.Errorf("设备已附加: %s", busid)
		}
	}
	m.ports = append(m.ports, Port{
		Index: fmt.Sprintf("%02d", len(m.ports)), Speed: "Full Speed(12Mbps)",
		Name: name, VendorID: "0529", ProductID: "0620", Remote: host, BusID: busid,
	})
	return nil
}

func (m *MockRunner) Detach(port string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.ports {
		if p.Index == port {
			m.ports = append(m.ports[:i], m.ports[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("端口不存在: %s", port)
}

func (m *MockRunner) ListPorts() ([]Port, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = time.Now()
	return append([]Port(nil), m.ports...), nil
}
