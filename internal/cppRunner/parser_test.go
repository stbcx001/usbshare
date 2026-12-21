package cppRunner

import (
	"testing"
)

// 来自本机实测 libusb_server.exe `l` 命令输出（含日志行）。
const sampleList = `[2026-12-20 21:18:13.735] [info] List all usb devices in the host
Device name: BY Tech-Gaming Keyboard (unbinded)
busid: 2-11
  VID: 0x258a
  PID: 0x15e
  USB version: 2.0.0
  Class: 0x 0
  Speed: 12 Mbps (Full)

Device name: Unknown Manufacturer-Unknown Product (unbinded)
busid: 2-13
  VID: 0x8087
  PID: 0x32
  USB version: 2.0.1
  Class: 0xe0
  Speed: 12 Mbps (Full)

Device name: JBL PS3500-JBL PS3500 (available)
busid: 2-14
  VID: 0x4c4a
  PID: 0x4155
  USB version: 1.1.0
  Class: 0x 0
  Speed: 12 Mbps (Full)
`

func TestParseLocalList(t *testing.T) {
	devices := ParseLocalList(sampleList)
	if len(devices) != 3 {
		t.Fatalf("期望 3 个设备，得到 %d: %+v", len(devices), devices)
	}
	checks := []struct {
		idx        int
		busid, vid string
		pid        string
		shared     bool
	}{
		{0, "2-11", "258a", "015e", false},
		{1, "2-13", "8087", "0032", false},
		{2, "2-14", "4c4a", "4155", true},
	}
	for _, c := range checks {
		d := devices[c.idx]
		if d.BusID != c.busid || d.VendorID != c.vid || d.ProductID != c.pid || d.Shared != c.shared {
			t.Errorf("设备 %d 不符: %+v", c.idx, d)
		}
	}
}

func TestParseBoundList(t *testing.T) {
	out := `available devices:
	No.1 device 2-14
	No.2 device 1-3

using devices:
	No.1 device 2-11
`
	bound := ParseBoundList(out)
	if !bound["2-14"] || !bound["1-3"] || !bound["2-11"] {
		t.Errorf("解析已绑定设备失败: %+v", bound)
	}
	if len(bound) != 3 {
		t.Errorf("期望 3 个已绑定设备，得到 %d", len(bound))
	}
}
