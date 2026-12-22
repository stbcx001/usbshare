package usbip

import (
	"regexp"
	"strings"
)

var (
	// usbipd list: BUSID VID:PID DEVICE STATE
	// 例: 2-9  0781:5571  SanDisk Ultra  Shared
	localLineRE = regexp.MustCompile(`^(\S+)\s+([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\s+(.+?)\s{2,}(Not shared|Shared|Attached|Not Shared)\s*$`)

	// usbip list -r 的单个设备行。
	//   Linux usbip:   3-2: unknown vendor : unknown product (1005:b113)
	//   usbip-win2:    1-14    : unknown vendor : unknown product (4c4a:4155)
	// 两种格式都允许 busid 与冒号之间存在空白。
	remoteLineRE = regexp.MustCompile(`^\s+(\d+[-.0-9]*)\s*:\s*(.*?)\s*\(([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\)\s*$`)

	// usbip port 解析用正则，兼容多种客户端输出：
	//   usbip-win2 0.9.8.1:  Port 01: device in use at Full Speed(12Mbps)
	//                             unknown vendor : unknown product (4c4a:4155)
	//                               -> usbip://127.0.0.1:3240/1-14
	//   旧格式:              Port 00: at Full Speed(12Mbps) : unknown vendor : unknown product (0781:5571)
	//                            2-9 -> usbip://192.168.1.100:3240/2-9
	//   Linux usbip:         Port 00: <Port in Use> at High Speed(480Mbps)
	//                            Unknown vendor : Unknown product (0951:1666)
	//                            2-1 -> usbip://192.168.1.1:3240/2-1
	portStartRE     = regexp.MustCompile(`^Port\s+(\d+):\s*(.*)$`)
	portSpeedRE     = regexp.MustCompile(`\bat\s+([^:]+?)\s*(?:$|:)`)
	portHeaderDevRE = regexp.MustCompile(`:\s*([^:].*?)\s*\(([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\)\s*$`)
	portDevLineRE   = regexp.MustCompile(`^\s+(.+?)\s*\(([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\)\s*$`)
	// 路由行：`2-9 -> usbip://host:port/2-9` 或 `-> usbip://host:port/1-14`（箭头前无 busid）。
	portRouteRE = regexp.MustCompile(`^\s*(?:(\S+)\s+)?->\s*usbip://([^/]+)/(\S+)\s*$`)
)

// ParseLocalList 解析 usbipd list 输出。
func ParseLocalList(out string) []Device {
	var devices []Device
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		m := localLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		state := m[5]
		devices = append(devices, Device{
			BusID:     m[1],
			VendorID:  strings.ToLower(m[2]),
			ProductID: strings.ToLower(m[3]),
			Name:      strings.TrimSpace(m[4]),
			State:     state,
			Shared:    strings.EqualFold(state, "Shared"),
			Attached:  strings.EqualFold(state, "Attached"),
		})
	}
	return devices
}

// ParseRemoteList 解析 usbip list -r 输出（兼容 Linux usbip 与 usbip-win2 的格式）。
func ParseRemoteList(out string) []RemoteDevice {
	var devices []RemoteDevice
	var path string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), ":") && strings.Contains(line, "/sys/") {
			path = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ":"))
		}
		m := remoteLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := strings.TrimSpace(m[2])
		if name == "" {
			name = "unknown device"
		}
		devices = append(devices, RemoteDevice{
			BusID:     m[1],
			Name:      name,
			VendorID:  strings.ToLower(m[3]),
			ProductID: strings.ToLower(m[4]),
			Path:      path,
		})
		path = ""
	}
	return devices
}

// ParsePorts 解析 usbip port 输出，兼容 usbip-win2 0.9.8.1、旧格式与 Linux usbip。
//
// 每个端口以 `Port NN:` 头部行开始，后续行可能包含设备描述行（带 (VID:PID)）
// 与路由行（`[busid] -> usbip://host:port/busid`）。
func ParsePorts(out string) []Port {
	var ports []Port
	cur := -1
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if m := portStartRE.FindStringSubmatch(trimmed); m != nil {
			p := Port{Index: m[1]}
			rest := m[2]
			if sm := portSpeedRE.FindStringSubmatch(rest); sm != nil {
				p.Speed = strings.TrimSpace(sm[1])
			}
			// 旧格式把设备信息放在头部同一行：Port 00: at Full Speed(12Mbps) : vendor : product (VID:PID)
			if dm := portHeaderDevRE.FindStringSubmatch(rest); dm != nil {
				p.Name = strings.TrimSpace(dm[1])
				p.VendorID = strings.ToLower(dm[2])
				p.ProductID = strings.ToLower(dm[3])
			}
			ports = append(ports, p)
			cur = len(ports) - 1
			continue
		}
		if cur < 0 {
			continue
		}
		if rm := portRouteRE.FindStringSubmatch(line); rm != nil {
			if rm[1] != "" {
				ports[cur].BusID = rm[1]
			} else if ports[cur].BusID == "" {
				// usbip-win2 的路由行箭头前没有 busid，从 URL 路径中取。
				ports[cur].BusID = rm[3]
			}
			ports[cur].Remote = normalizeRemote(rm[2])
			continue
		}
		// 设备描述行：`unknown vendor : unknown product (4c4a:4155)`
		if ports[cur].VendorID == "" {
			if dm := portDevLineRE.FindStringSubmatch(line); dm != nil {
				ports[cur].Name = strings.TrimSpace(dm[1])
				ports[cur].VendorID = strings.ToLower(dm[2])
				ports[cur].ProductID = strings.ToLower(dm[3])
			}
		}
	}
	for i := range ports {
		if ports[i].Name == "" {
			ports[i].Name = "unknown device"
		}
	}
	return ports
}

// normalizeRemote 规范化 usbip port 输出中的远端地址。
// usbip-win2 对 IPv6 地址输出为 `usbip://::1:3240/1-14`（无方括号），
// 显示层整理为规范的 `[::1]:3240`；IPv4 与主机名形式保持不变。
func normalizeRemote(remote string) string {
	if remote == "" || strings.HasPrefix(remote, "[") || strings.Count(remote, ":") <= 1 {
		return remote
	}
	i := strings.LastIndex(remote, ":")
	if i <= 0 || i == len(remote)-1 {
		return remote
	}
	host, port := remote[:i], remote[i+1:]
	if strings.Contains(host, ":") {
		return "[" + host + "]:" + port
	}
	return remote
}
