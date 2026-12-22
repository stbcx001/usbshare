package usbip

import (
	"reflect"
	"testing"
)

func TestParseLocalList(t *testing.T) {
	out := `Connected:
BUSID  VID:PID    DEVICE                                                        STATE
1-1    046d:c52b  Logitech USB Receiver                                         Not shared
2-9    0781:5571  SanDisk Ultra                                                 Shared
3-4    0529:0620  SafeNet Aladdin Token                                         Attached
`
	got := ParseLocalList(out)
	if len(got) != 3 {
		t.Fatalf("期望 3 个设备，实际 %d: %+v", len(got), got)
	}
	if got[0].BusID != "1-1" || got[0].VendorID != "046d" || got[0].Shared {
		t.Errorf("设备0解析错误: %+v", got[0])
	}
	if got[1].BusID != "2-9" || !got[1].Shared || got[1].State != "Shared" {
		t.Errorf("设备1解析错误: %+v", got[1])
	}
	if got[2].BusID != "3-4" || !got[2].Attached {
		t.Errorf("设备2解析错误: %+v", got[2])
	}
}

func TestParseRemoteList(t *testing.T) {
	out := `Exportable USB devices
======================
 - 192.168.1.9
        3-2: unknown vendor : unknown product (1005:b113)
           : /sys/devices/pci0000:00/usb3/3-2
           : (Defined at Interface level) (00/00/00)

        3-3.2: SafeNet Aladdin Token (0529:0620)
           : /sys/devices/pci0000:00/usb3/3-3.2
`
	got := ParseRemoteList(out)
	if len(got) != 2 {
		t.Fatalf("期望 2 个设备，实际 %d: %+v", len(got), got)
	}
	if got[0].BusID != "3-2" || got[0].VendorID != "1005" {
		t.Errorf("设备0解析错误: %+v", got[0])
	}
	if got[1].BusID != "3-3.2" || got[1].VendorID != "0529" {
		t.Errorf("设备1解析错误: %+v", got[1])
	}
}

func TestParsePorts(t *testing.T) {
	out := `Port 00: at Full Speed(12Mbps) : unknown vendor : unknown product (0781:5571)
        2-9 -> usbip://192.168.1.100:3240/2-9
Port 01: at High Speed(480Mbps) : SafeNet Aladdin Token (0529:0620)
        3-4 -> usbip://192.168.1.100:3240/3-4
`
	got := ParsePorts(out)
	if len(got) != 2 {
		t.Fatalf("期望 2 个端口，实际 %d: %+v", len(got), got)
	}
	want := Port{
		Index: "00", Speed: "Full Speed(12Mbps)", Name: "unknown vendor : unknown product",
		VendorID: "0781", ProductID: "5571", Remote: "192.168.1.100:3240", BusID: "2-9",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("端口0解析错误:\n got: %+v\nwant: %+v", got[0], want)
	}
	if got[1].Index != "01" || got[1].BusID != "3-4" || got[1].Remote != "192.168.1.100:3240" {
		t.Errorf("端口1解析错误: %+v", got[1])
	}
}

// TestParseRemoteListUSBIPWin2 覆盖 usbip-win2 0.9.8.1 的 `usbip list -r` 实测输出：
// busid 与冒号之间有多个空格（与 Linux usbip 的 `3-2: ...` 不同）。
func TestParseRemoteListUSBIPWin2(t *testing.T) {
	out := "Exportable USB devices\r\n" +
		"======================\r\n" +
		"   1-14    : unknown vendor : unknown product (4c4a:4155)\r\n" +
		"           : USB\\VID_4C4A&PID_4155\\4250315A34393711\r\n" +
		"           : (Defined at Interface level) (00/00/00)\r\n" +
		"           :  0 - Mass Storage/SCSI/Bulk-Only (08/06/50)\r\n" +
		"           :  1 - Audio/Control Device/? (01/01/00)\r\n" +
		"\r\n"
	got := ParseRemoteList(out)
	if len(got) != 1 {
		t.Fatalf("期望 1 个设备，实际 %d: %+v", len(got), got)
	}
	d := got[0]
	if d.BusID != "1-14" || d.VendorID != "4c4a" || d.ProductID != "4155" || d.Name != "unknown vendor : unknown product" {
		t.Errorf("解析错误: %+v", d)
	}
}

// TestParsePortsUSBIPWin2 覆盖 usbip-win2 0.9.8.1 的 `usbip port` 实测输出：
// 头部行不含设备信息，设备描述单独一行，路由行箭头前没有 busid。
func TestParsePortsUSBIPWin2(t *testing.T) {
	out := "Imported USB devices\r\n" +
		"====================\r\n" +
		"Port 01: device in use at Full Speed(12Mbps)\r\n" +
		"         unknown vendor : unknown product (4c4a:4155)\r\n" +
		"           -> usbip://127.0.0.1:3240/1-14\r\n" +
		"           -> remote bus/dev: 001/014\r\n" +
		"           -> serial: \r\n" +
		"           -> mode: zero-copy\r\n"
	got := ParsePorts(out)
	if len(got) != 1 {
		t.Fatalf("期望 1 个端口，实际 %d: %+v", len(got), got)
	}
	want := Port{
		Index: "01", Speed: "Full Speed(12Mbps)", Name: "unknown vendor : unknown product",
		VendorID: "4c4a", ProductID: "4155", Remote: "127.0.0.1:3240", BusID: "1-14",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("端口0解析错误:\n got: %+v\nwant: %+v", got[0], want)
	}
}

// TestParsePortsUSBIPWin2IPv6 覆盖 usbip-win2 通过 IPv6 主机附加时的 port 输出：
// 路由为 `usbip://::1:3240/1-14`（无方括号），Remote 规范化为 `[::1]:3240`。
func TestParsePortsUSBIPWin2IPv6(t *testing.T) {
	out := "Imported USB devices\r\n" +
		"====================\r\n" +
		"Port 01: device in use at Full Speed(12Mbps)\r\n" +
		"         unknown vendor : unknown product (4c4a:4155)\r\n" +
		"           -> usbip://::1:3240/1-14\r\n" +
		"           -> remote bus/dev: 001/014\r\n"
	got := ParsePorts(out)
	if len(got) != 1 {
		t.Fatalf("期望 1 个端口，实际 %d: %+v", len(got), got)
	}
	if got[0].Remote != "[::1]:3240" || got[0].BusID != "1-14" {
		t.Errorf("解析错误: %+v", got[0])
	}
}
