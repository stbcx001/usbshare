# USBShare

把 USB/IP 工具封装成一个 **WebView2 原生窗口**的服务端/客户端一体桌面应用。单个 exe、同一个窗口内同时提供两种角色：

- **服务端**：共享本机 USB 设备（含加密狗、证书/智能卡类设备）给网络上的客户端
- **客户端**：附加远端共享的 USB 设备，虚拟成本地设备，商业软件可直接识别

界面使用 **Microsoft Edge WebView2** 呈现（`github.com/jchv/go-webview2`，纯 Go 实现、不依赖 CGO、无需系统浏览器）；服务端与客户端安装包**已内嵌进 exe**（约 37 MB），单文件即可在界面内一键安装。

![服务端界面](docs/screenshot-server.png)

## 交付物

| 文件 | 说明 |
| --- | --- |
| `dist/usbshare.exe` | 可执行程序（单文件约 37 MB，已内嵌两个安装包；WebView2 窗口，无控制台） |
| `installers/usbipd-win_5.3.0_x64.msi` | 服务端 usbipd-win 5.3.0（x64）MSI 安装包（源文件副本，已内嵌进 exe） |
| `installers/USBip-0.9.8.1-x64.exe` | 客户端 usbip-win2 0.9.8.1（x64）安装程序（官方只提供 exe，无 MSI；已内嵌进 exe） |
| `docs/screenshot-server.png`、`docs/screenshot-client.png` | 界面截图 |
| `assets/`、`tools/make_icon.py` | 应用图标、manifest（DPI 感知）与图标生成脚本 |

## 运行要求

- Windows 10（1809 及以上）/ Windows 11，x64
- **Microsoft Edge WebView2 Runtime**（Win11 及多数已更新的 Win10 自带；缺失时程序会提示并自动回退到系统浏览器应用模式）
- 共享 / 附加设备需要**管理员权限**：界面会显示当前权限状态，非管理员时提供“以管理员身份重启”按钮
- 安装工具时需要在 UAC 弹窗中点击“是”

## 快速开始

1. 双击运行 `dist\usbshare.exe`（建议右键 **以管理员身份运行**；普通运行后也可在界面点“以管理员身份重启”）。
2. 首次使用，在“服务端 / 客户端”页签顶部点击 **安装服务端 / 安装客户端**：
   程序把内嵌在 exe 中的安装包释放到 `%LOCALAPPDATA%\USBShare\installers`（已释放且大小一致时直接复用），以管理员身份启动安装向导；完成后界面状态自动刷新为“已安装”。**不需要**把 `installers` 目录放在 exe 旁边。
3. **服务端**页签：查看“本机局域网地址”，在设备列表中找到加密狗，点击 **共享**。
4. **客户端**页签：输入主机 IP → **连接并列出设备** → 点击目标设备的 **附加**。
5. 打开设备管理器确认设备出现，再启动商业软件验证授权。

关闭窗口即退出程序；若使用 `cpp` 后端，后台的 `libusb_server.exe` 也会一并停止。

## 功能

- **安装包内嵌、单文件安装**：服务端 MSI 与客户端安装程序通过 `go:embed` 编入 exe；界面按钮一键释放并安装（UAC 提权、等待安装程序结束、捕获退出码）→ 无需重启程序，状态实时刷新；`--installers-dir` 可用外部目录覆盖内置版本
- **权限自检**：显示是否管理员；非管理员可一键“以管理员身份重启”（`ShellExecute runas`，保留原命令行参数）
- 服务状态检测：usbipd-win / usbip-win2 安装状态、版本、服务运行状态（直接调用 SCM API，不依赖 `sc.exe`）
- 本机设备列表：BUSID / VID:PID / 设备名 / 共享状态，一键共享与取消共享
- 远端设备管理：按主机地址列出可共享设备，一键附加与分离；主机地址支持 **IPv4 与 IPv6**（如 `192.168.1.113`、`::1`、`[::1]`、`fd1c:97:7686:0:98fc:dffc:99c:d9f`，链路本地 `fe80::…%接口索引` 也可）
- 已附加端口管理：查看当前附加的设备与远端地址
- 本机地址探测：自动列出 IPv4 与 IPv6（全局单播 / ULA，过滤链路本地）地址，点击复制
- 配置持久化：记住上次主机地址等（`config.json` 位于 exe 同目录）
- 演示模式（`--mock`）：无 USB/IP 工具环境也能体验完整界面

## 界面

以下截图为演示模式（`--mock`，模拟数据）下的界面，本机 IP 已替换为示例地址：

**服务端页签**：

![服务端](docs/screenshot-server.png)

**客户端页签**：

![客户端](docs/screenshot-client.png)

## 命令行参数

| 参数 | 说明 |
| --- | --- |
| `--mock` | 演示模式：使用模拟数据，不调用真实 USB/IP 工具 |
| `--port N` | 本地管理端口（默认自动选择；仅监听 `127.0.0.1`，被占用时自动回退） |
| `--backend usbipd\|cpp` | 服务端后端，默认 `usbipd`；`cpp` 使用 usbipdcpp 的 `libusb_server.exe`（需 `--cpp-path`） |
| `--cpp-path PATH` | `libusb_server.exe` 路径（backend=cpp） |
| `--installers-dir DIR` | 外部安装包目录（可选；指定后优先于内嵌在 exe 中的安装包，便于升级/替换） |
| `--tab server\|client\|guide` | 启动时默认显示的页签 |
| `--no-gui` | 不创建 WebView2 窗口，仅启动本地 HTTP 服务（配合 `--browser` 或自行访问，端口见日志） |
| `--browser` | 使用浏览器应用模式（`msedge --app`）打开界面，不使用 WebView2 窗口 |
| `--debug` | 开启 WebView2 开发者工具（F12） |
| `--version` | 显示版本信息 |

日志写入 exe 同目录的 `usbshare.log`（不可写时写到系统临时目录）。

## 项目结构

```
usbshare/
├── cmd/usbshare/          # 主程序：WebView2 窗口 + 本地 HTTP 服务 + 生命周期管理
├── internal/
│   ├── gui/               # WebView2 原生窗口封装（go-webview2，WebView2Loader 内存加载）
│   ├── app/               # HTTP API、配置、安装包发现/释放、安装与提权（ShellExecuteExW）
│   ├── installers/        # 内嵌安装包：data/ 下的 MSI/EXE 经 go:embed 编入 exe
│   ├── usbip/             # usbipd-win / usbip-win2 命令封装与输出解析（真实 + Mock）
│   ├── cppRunner/         # 可选：usbipdcpp libusb_server.exe 长进程后端
│   └── web/               # 内嵌 Web 前端（HTML / CSS / JS）
├── installers/            # 安装包源文件副本（与内嵌版本一致，便于直接取用/分发）
├── assets/                # 应用图标、manifest
├── tools/make_icon.py     # 图标生成脚本（PIL）
├── docs/                  # 截图与文档
└── dist/                  # 编译产物 usbshare.exe
```

## 从源码编译

需要 Go 1.23+（Windows）。**不需要 gcc / CGO**：WebView2 窗口用纯 Go 的 `go-webview2` 实现，`WebView2Loader.dll` 已内嵌在依赖库中并从内存加载；两个安装包通过 `go:embed` 编入 exe，编译前无需额外步骤。

> 更新安装包时，同时替换 `internal/installers/data/`（编入 exe）与 `installers/`（源副本）中的文件后重新编译；`go test ./internal/app` 中的 `TestEmbeddedInstallersMatchProjectDir` 会校验两处内容一致。

```bash
# 可选：重新生成图标
python tools/make_icon.py
# 可选：重新生成 Windows 资源（图标 + manifest + DPI 感知；已随仓库提供）
go run github.com/akavel/rsrc@v0.10.2 -ico assets/icon.ico -manifest assets/app.manifest -o cmd/usbshare/rsrc_windows_amd64.syso

go test ./...
go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=2.0.2" -o dist/usbshare.exe ./cmd/usbshare
```

## 本地 API（仅监听 127.0.0.1）

界面与后端通过本机 HTTP JSON 接口通信，也可用于脚本调用：

| 接口 | 方法 | 说明 |
| --- | --- | --- |
| `/api/status` | GET | 工具状态、后端、安装包信息、版本、管理员权限 |
| `/api/devices` | GET | 本机 USB 设备列表 |
| `/api/share`、`/api/unshare` | POST | 共享 / 取消共享（`{busid}`） |
| `/api/remote?host=IP` | GET | 远端主机可共享设备 |
| `/api/attach`、`/api/detach` | POST | 附加（`{host, busid}`）/ 分离（`{port}`） |
| `/api/ports` | GET | 已附加端口 |
| `/api/hostinfo` | GET | 本机局域网 IPv4 地址 |
| `/api/install` | POST | 用内置安装包安装工具（`{role: "host"|"client"}`），同步返回结果 |
| `/api/restart-admin` | POST | 以管理员身份重启（非管理员时生效） |
| `/api/heartbeat`、`/api/quit` | POST | 仅浏览器模式使用：心跳与关窗退出 |

## 安全说明

- USB/IP 协议**没有内置认证**（usbipd 后端 TCP 3240，cpp 后端 TCP 53240）。请勿在未加密的公网使用。
- 建议把防火墙规则限制到客户端 IP，或用 Tailscale 等 VPN 组网。
- 安装与提权动作必须由用户在界面点击并确认 UAC 后才会执行；程序本身不修改系统驱动。

## 兼容性提醒

部分 HASP / Sentinel HL 驱动会拒绝 USB/IP 抽象层（设备可见但软件报“无授权”）。官方测试列表已确认可用的相关设备包括 SafeNet Aladdin Token、WIBU CmStick Dongle、Argolis 智能卡读卡器、Yubikey 5、Nitrokey 3。若实测失败，备选方案是 VirtualHere（商业）或硬件 USB 延长线。

## 备注

- 客户端 usbip-win2 官方只发布 `.exe` 安装程序（NSIS 向导），没有 MSI；服务端 usbipd-win 为 MSI。二者都已放在 `installers/`，界面可自动识别。
- `usbip-win2` 安装带 WHLK 认证驱动，无需测试签名模式；安装过程可能重启 USB 3.0 设备，请避开重要时段。
- WebView2 用户数据位于 `%LOCALAPPDATA%\USBShare\WebView2`。
- 内嵌安装包会在程序启动时释放到 `%LOCALAPPDATA%\USBShare\installers`（约 30 MB；文件已存在且大小一致则跳过），界面“使用指南”中会显示该路径；安装程序从该目录运行。
- 安装包优先级：`--installers-dir` 指定的外部目录 > 内嵌在 exe 中的安装包 > 程序目录/当前目录下的 `installers`（兜底）。
- 致谢：[go-webview2](https://github.com/jchv/go-webview2)（MIT）、[usbipd-win](https://github.com/dorssel/usbipd-win)、[usbip-win2](https://github.com/vadimgrn/usbip-win2)、[rsrc](https://github.com/akavel/rsrc)。
