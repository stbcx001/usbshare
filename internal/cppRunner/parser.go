package cppRunner

import (
	"regexp"
	"strings"

	"github.com/stbcx001/usbshare/internal/usbip"
)

// libusb_server 的 l 命令输出格式（实测）：
//
//	Device name: BY Tech-Gaming Keyboard (unbinded)
//	busid: 2-11
//	  VID: 0x258a
//	  PID: 0x15e
//	  USB version: 2.0.0
//	  Class: 0x 0
//	  Speed: 12 Mbps (Full)
var (
	// 实测状态词：unbinded（未绑定）、available（已绑定待连接）、in use / attached（使用中）。
	cppNameRE  = regexp.MustCompile(`^Device name:\s*(.*?)\s*\((binded|unbinded|bound|unbound|available|in use|attached)\)\s*$`)
	cppBusidRE = regexp.MustCompile(`^busid:\s*(\S+)`)
	cppVIDRE   = regexp.MustCompile(`^\s*VID:\s*(0x)?([0-9a-fA-F]{2,4})`)
	cppPIDRE   = regexp.MustCompile(`^\s*PID:\s*(0x)?([0-9a-fA-F]{2,4})`)
)

// ParseLocalList 解析 libusb_server 的 l 命令输出为设备列表。
func ParseLocalList(out string) []usbip.Device {
	var devices []usbip.Device
	var cur *usbip.Device
	flush := func() {
		if cur != nil && cur.BusID != "" {
			if cur.Name == "" {
				cur.Name = "unknown device"
			}
			devices = append(devices, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if m := cppNameRE.FindStringSubmatch(line); m != nil {
			flush()
			st := strings.ToLower(m[2])
			isBound := st == "binded" || st == "bound" || st == "available" || strings.HasPrefix(st, "in use") || st == "attached"
			cur = &usbip.Device{
				Name:   strings.TrimSpace(m[1]),
				State:  map[bool]string{true: "Shared", false: "Not shared"}[isBound],
				Shared: isBound,
			}
			continue
		}
		if cur == nil {
			continue
		}
		if m := cppBusidRE.FindStringSubmatch(line); m != nil {
			cur.BusID = m[1]
		} else if m := cppVIDRE.FindStringSubmatch(line); m != nil {
			cur.VendorID = pad4(m[2])
		} else if m := cppPIDRE.FindStringSubmatch(line); m != nil {
			cur.ProductID = pad4(m[2])
		}
	}
	flush()
	return devices
}

// pad4 把 VID/PID 补零对齐到 4 位（usbipd 输出为 4 位，便于统一显示）。
func pad4(s string) string {
	s = strings.ToLower(s)
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}

// ParseBoundList 解析 d 命令输出中的 busid，返回已绑定设备集合。
// 输出片段：available devices:\n\tNo.1 device 2-14\n\nusing devices:
var cppBoundRE = regexp.MustCompile(`No\.\d+\s+device\s+(\S+)`)

func ParseBoundList(out string) map[string]bool {
	result := map[string]bool{}
	for _, m := range cppBoundRE.FindAllStringSubmatch(out, -1) {
		result[m[1]] = true
	}
	return result
}
