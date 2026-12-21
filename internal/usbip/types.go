// Package usbip 封装 usbipd-win（服务端）与 usbip-win2（客户端）命令行工具。
//
// 设计要点：
//   - 用 Runner 接口隔离真实命令与 mock 数据，便于在无 USB/IP 环境的机器上验证 GUI。
//   - 所有解析都基于命令的纯文本输出，不依赖外部库。
package usbip

// ToolInfo 描述一个外部工具的安装状态。
type ToolInfo struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	Service   string `json:"service"`
}

// ToolStatus 是两个角色的工具状态汇总。
type ToolStatus struct {
	HostTool   ToolInfo `json:"hostTool"`
	ClientTool ToolInfo `json:"clientTool"`
	IsAdmin    bool     `json:"isAdmin"`
}

// Device 是本机 USB 设备（usbipd list 的一行）。
type Device struct {
	BusID     string `json:"busid"`
	VendorID  string `json:"vendorId"`
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Shared    bool   `json:"shared"`
	Attached  bool   `json:"attached"`
}

// RemoteDevice 是远端主机可共享的设备（usbip list -r 的一行）。
type RemoteDevice struct {
	BusID     string `json:"busid"`
	VendorID  string `json:"vendorId"`
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	Path      string `json:"path"`
}

// Port 是客户端已附加的远端设备（usbip port 的一个端口）。
type Port struct {
	Index     string `json:"index"`
	Speed     string `json:"speed"`
	Name      string `json:"name"`
	VendorID  string `json:"vendorId"`
	ProductID string `json:"productId"`
	Remote    string `json:"remote"`
	BusID     string `json:"busid"`
}

// Runner 抽象了所有 USB/IP 操作，便于替换实现。
type Runner interface {
	Status() ToolStatus
	ListLocal() ([]Device, error)
	Bind(busid string) error
	Unbind(busid string) error
	ListRemote(host string) ([]RemoteDevice, error)
	Attach(host, busid string) error
	Detach(port string) error
	ListPorts() ([]Port, error)
}
