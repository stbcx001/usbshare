'use strict';

let lastHost = '';
let currentBackend = 'usbipd';
let currentUsbPort = 3240;
let busyInstall = false;

function $(id) { return document.getElementById(id); }
function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  }[c]));
}
function fmtSize(bytes) {
  if (!bytes) return '';
  if (bytes >= 1048576) return (bytes / 1048576).toFixed(1) + ' MB';
  return Math.round(bytes / 1024) + ' KB';
}

async function api(path, options = {}) {
  try {
    const resp = await fetch(path, {
      ...options,
      headers: { 'Content-Type': 'application/json', ...(options.headers || {}) }
    });
    const data = await resp.json();
    if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
    return data.data;
  } catch (e) {
    throw new Error(e.message || '网络错误');
  }
}

function toast(msg, type = 'success') {
  const el = $('toast');
  el.textContent = msg;
  el.className = 'toast toast-' + type;
  clearTimeout(el._timer);
  el._timer = setTimeout(() => el.classList.add('hidden'), 3200);
}

function setFooter(msg) { $('footerStatus').textContent = msg; }

// ---------- 标签切换 ----------
document.querySelectorAll('.tab').forEach(tab => {
  tab.addEventListener('click', () => {
    document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
    document.querySelectorAll('.panel').forEach(p => p.classList.remove('active'));
    tab.classList.add('active');
    $('panel-' + tab.dataset.tab).classList.add('active');
  });
});

// ---------- 状态 ----------
async function loadStatus() {
  try {
    const data = await api('/api/status');
    const mock = data.mock;
    const backend = data.backend || 'usbipd';
    const usbPort = data.usbPort || (backend === 'cpp' ? 53240 : 3240);
    const inst = data.installers || { host: {}, client: {} };
    currentBackend = backend;
    currentUsbPort = usbPort;

    if (data.version) $('version').textContent = 'v' + data.version;

    // badge：演示模式显示"演示模式"；真实模式显示后端来源（cpp / usbipd 都是有用的区分信息）。
    if (mock) {
      $('modeBadge').textContent = '演示模式';
      $('modeBadge').className = 'badge badge-mock';
    } else {
      $('modeBadge').textContent = backend === 'cpp' ? 'usbipdcpp 后端' : 'usbipd-win 后端';
      $('modeBadge').className = 'badge badge-real';
    }
    $('modeBadge').classList.remove('hidden');

    // 动态更新端口提示与页脚
    const portHint = document.getElementById('portHint');
    if (portHint) {
      portHint.textContent = '共享设备监听 TCP ' + usbPort + ' 端口（' + (backend === 'cpp' ? 'usbipdcpp' : 'usbipd-win') + '）。首次使用请确保防火墙已放行，且仅允许受信任的客户端访问。';
    }
    const footerBackend = document.getElementById('footerBackend');
    if (footerBackend) {
      footerBackend.textContent = 'USBShare' + (data.version ? ' v' + data.version : '') + ' · WebView2 · ' + (backend === 'cpp' ? 'usbipdcpp + usbip-win2' : 'usbipd-win + usbip-win2');
    }
    const guideInstall = document.getElementById('guideInstall');
    if (guideInstall) {
      guideInstall.textContent = backend === 'cpp'
        ? '主机: 解压 usbipdcpp（用 --cpp-path 指定 libusb_server.exe）\n客户端: winget install --id vadimgrn.usbip-win2 -e'
        : '主机: winget install usbipd\n客户端: winget install --id vadimgrn.usbip-win2 -e';
    }

    const st = data.tools;
    const instHostOk = !!(inst.host && inst.host.exists);
    const instClientOk = !!(inst.client && inst.client.exists);

    // 服务端工具状态
    let hostHtml = st.hostTool.installed
      ? '<span class="tool-chip tool-ok"><span class="tool-dot"></span>' + esc(st.hostTool.name) + ' ' + esc(st.hostTool.version) + (st.hostTool.service ? ' · ' + esc(st.hostTool.service) : '') + '</span>'
      : '<span class="tool-chip tool-miss"><span class="tool-dot"></span>未安装 ' + esc(st.hostTool.name) + '</span>';
    if (!st.hostTool.installed && !mock && instHostOk && backend !== 'cpp') {
      hostHtml += '<button class="btn btn-sm btn-install" onclick="installTool(\'host\')">安装服务端</button>';
    }

    // 客户端工具状态
    let clientHtml = st.clientTool.installed
      ? '<span class="tool-chip tool-ok"><span class="tool-dot"></span>' + esc(st.clientTool.name) + ' ' + esc(st.clientTool.version) + '</span>'
      : '<span class="tool-chip tool-miss"><span class="tool-dot"></span>未安装 ' + esc(st.clientTool.name) + '</span>';
    if (!st.clientTool.installed && !mock && instClientOk) {
      clientHtml += '<button class="btn btn-sm btn-install" onclick="installTool(\'client\')">安装客户端</button>';
    }

    // 管理员权限状态
    const adminChip = st.isAdmin
      ? '<span class="tool-chip tool-ok"><span class="tool-dot"></span>管理员权限</span>'
      : '<span class="tool-chip tool-miss"><span class="tool-dot"></span>非管理员权限（共享/附加可能失败）</span>' +
        '<button class="btn btn-sm btn-elevate" onclick="restartAdmin()">以管理员身份重启</button>';

    $('hostToolStatus').innerHTML = hostHtml + adminChip;
    $('clientToolStatus').innerHTML = clientHtml + adminChip;

    // 指南页：内置安装包信息
    const info = $('installerInfo');
    if (info) {
      const parts = [];
      if (instHostOk) parts.push('<div><span class="inst-tag">服务端</span>' + esc(inst.host.name) + ' <span class="muted">' + fmtSize(inst.host.size) + '</span></div>');
      if (instClientOk) parts.push('<div><span class="inst-tag">客户端</span>' + esc(inst.client.name) + ' <span class="muted">' + fmtSize(inst.client.size) + '</span></div>');
      const srcLabel = inst.source === 'embedded'
        ? '内置安装包（已嵌入程序，释放至 ' + esc(inst.dir || '') + '）'
        : (inst.dir ? '外部安装包目录（' + esc(inst.dir) + '）' : '安装包');
      info.innerHTML = parts.length
        ? '<div class="installer-title">' + srcLabel + '</div>' + parts.join('')
        : '<div class="installer-empty">未找到可用的安装包</div>';
    }

    if (data.config && data.config.lastHost) {
      $('hostInput').value = data.config.lastHost;
      lastHost = data.config.lastHost;
    }

    if (!st.hostTool.installed && !mock) {
      if (backend === 'cpp') {
        showAlert('未找到 libusb_server.exe，请确认 usbipdcpp 已解压，或用 --cpp-path 指定路径后重启。');
      } else if (instHostOk) {
        showAlert('未检测到 usbipd-win（服务端）。点击下方“安装服务端”按钮，将使用内置安装包 ' + inst.host.name + ' 安装（需要管理员权限）。');
      } else {
        showAlert('未检测到 usbipd-win，服务端功能不可用。可运行 winget install usbipd，或把服务端安装包放入程序目录 installers 后重启本程序。');
      }
    } else if (!st.clientTool.installed && !mock) {
      if (instClientOk) {
        showAlert('未检测到 usbip-win2（客户端）。点击下方“安装客户端”按钮，将使用内置安装包 ' + inst.client.name + ' 安装（需要管理员权限）。');
      } else {
        showAlert('未检测到 usbip-win2，客户端功能不可用。可运行 winget install --id vadimgrn.usbip-win2 -e，或把客户端安装包放入程序目录 installers 后重启本程序。');
      }
    } else {
      $('alertBar').classList.add('hidden');
    }
  } catch (e) {
    setFooter('状态加载失败: ' + e.message);
  }
}

function showAlert(msg) {
  $('alertBar').textContent = msg;
  $('alertBar').classList.remove('hidden');
}

// ---------- 内置安装包：一键安装服务端 / 客户端 ----------
async function installTool(role) {
  if (busyInstall) return;
  const label = role === 'host' ? '服务端 usbipd-win' : '客户端 usbip-win2';
  const ok = confirm(
    '将使用内置安装包安装 ' + label + '。\n\n' +
    '· 安装需要管理员权限，会弹出 UAC 确认框，请点击“是”。\n' +
    '· 随后会启动安装向导，请按提示完成（或等待进度条结束）。\n' +
    '· 安装完成后界面会自动刷新。\n\n' +
    '继续吗？'
  );
  if (!ok) return;

  busyInstall = true;
  document.querySelectorAll('.btn-install').forEach(b => { b.disabled = true; });
  setFooter('正在安装 ' + label + '，请在弹出的安装程序中完成操作...');
  toast('安装程序已启动，请完成安装向导');
  try {
    await api('/api/install', { method: 'POST', body: JSON.stringify({ role }) });
    toast(label + ' 安装完成');
    setFooter(label + ' 安装完成');
  } catch (e) {
    toast('安装未完成: ' + e.message, 'error');
    setFooter('安装未完成: ' + e.message);
  } finally {
    busyInstall = false;
    await loadStatus();
    await loadHostIPs();
    if (role === 'host') await loadDevices(); else await loadPorts();
  }
}

// ---------- 以管理员身份重新启动 ----------
async function restartAdmin() {
  const ok = confirm(
    '将以管理员身份重新启动 USBShare。\n\n' +
    '· 会弹出 UAC 确认框，请点击“是”。\n' +
    '· 当前窗口将自动关闭，并在管理员权限下重新打开。\n\n' +
    '继续吗？'
  );
  if (!ok) return;
  try {
    const res = await api('/api/restart-admin', { method: 'POST', body: '{}' });
    if (res && res.message) toast(res.message);
    setFooter('正在以管理员身份重启...');
  } catch (e) {
    toast('提权重启失败: ' + e.message, 'error');
    setFooter('提权重启失败: ' + e.message);
  }
}

// ---------- 主机 IP ----------
async function loadHostIPs() {
  try {
    const ips = await api('/api/hostinfo');
    if (!ips || ips.length === 0) {
      $('hostIPs').innerHTML = '<span class="muted">未检测到局域网地址</span>';
      return;
    }
    $('hostIPs').innerHTML = ips.map(i =>
      '<span class="ip-chip" title="点击复制' + (i.family === 'ipv6' ? ' (IPv6)' : '') + '" onclick="copyText(\'' + esc(i.ip) + '\')">' + esc(i.ip) + '</span>'
    ).join('');
  } catch (e) {
    $('hostIPs').textContent = '检测失败';
  }
}

function copyText(text) {
  if (navigator.clipboard) {
    navigator.clipboard.writeText(text).then(() => toast('已复制: ' + text));
  } else {
    toast('请手动复制: ' + text);
  }
}

// ---------- 服务端：设备列表 ----------
async function loadDevices() {
  try {
    const devices = await api('/api/devices');
    const tbody = $('deviceTableBody');
    if (!devices || devices.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" class="empty">未检测到 USB 设备</td></tr>';
      return;
    }
    tbody.innerHTML = devices.map(d => {
      let statusHtml, actionHtml;
      if (d.attached) {
        statusHtml = '<span class="status-pill status-attached">已附加</span>';
        actionHtml = '<button class="btn btn-sm btn-unshare" disabled>已占用</button>';
      } else if (d.shared) {
        statusHtml = '<span class="status-pill status-shared">已共享</span>';
        actionHtml = '<button class="btn btn-sm btn-unshare" onclick="unshare(\'' + esc(d.busid) + '\')">取消共享</button>';
      } else {
        statusHtml = '<span class="status-pill status-idle">未共享</span>';
        actionHtml = '<button class="btn btn-sm btn-share" onclick="share(\'' + esc(d.busid) + '\')">共享</button>';
      }
      return '<tr>' +
        '<td class="dev-id">' + esc(d.busid) + '</td>' +
        '<td class="dev-name">' + esc(d.name) + '</td>' +
        '<td class="dev-id">' + esc(d.vendorId) + ':' + esc(d.productId) + '</td>' +
        '<td>' + statusHtml + '</td>' +
        '<td>' + actionHtml + '</td>' +
      '</tr>';
    }).join('');
    setFooter('设备列表已更新 · ' + devices.length + ' 个设备');
  } catch (e) {
    $('deviceTableBody').innerHTML = '<tr><td colspan="5" class="empty">加载失败: ' + esc(e.message) + '</td></tr>';
    setFooter('设备加载失败: ' + e.message);
  }
}

async function share(busid) {
  setFooter('正在共享 ' + busid + '...');
  try {
    await api('/api/share', { method: 'POST', body: JSON.stringify({ busid }) });
    toast('已共享设备 ' + busid);
    await loadDevices();
  } catch (e) { toast('共享失败: ' + e.message, 'error'); setFooter('共享失败: ' + e.message); }
}

async function unshare(busid) {
  setFooter('正在取消共享 ' + busid + '...');
  try {
    await api('/api/unshare', { method: 'POST', body: JSON.stringify({ busid }) });
    toast('已取消共享 ' + busid);
    await loadDevices();
  } catch (e) { toast('取消共享失败: ' + e.message, 'error'); setFooter('取消共享失败: ' + e.message); }
}

// ---------- 客户端：远端设备 ----------
async function loadRemote() {
  const host = $('hostInput').value.trim();
  if (!host) { toast('请输入主机地址', 'error'); return; }
  setFooter('正在连接 ' + host + '...');
  try {
    const devices = await api('/api/remote?host=' + encodeURIComponent(host));
    lastHost = host;
    const tbody = $('remoteTableBody');
    if (!devices || devices.length === 0) {
      tbody.innerHTML = '<tr><td colspan="4" class="empty">该主机没有可共享设备</td></tr>';
    } else {
      tbody.innerHTML = devices.map(d =>
        '<tr>' +
        '<td class="dev-id">' + esc(d.busid) + '</td>' +
        '<td class="dev-name">' + esc(d.name) + '</td>' +
        '<td class="dev-id">' + esc(d.vendorId) + ':' + esc(d.productId) + '</td>' +
        '<td><button class="btn btn-sm btn-attach" onclick="attach(\'' + esc(host) + '\',\'' + esc(d.busid) + '\')">附加</button></td>' +
        '</tr>'
      ).join('');
    }
    setFooter('已连接 ' + host + ' · ' + (devices ? devices.length : 0) + ' 个设备');
    toast('连接成功');
  } catch (e) {
    $('remoteTableBody').innerHTML = '<tr><td colspan="4" class="empty">连接失败: ' + esc(e.message) + '</td></tr>';
    setFooter('连接失败: ' + e.message);
    toast('连接失败: ' + e.message, 'error');
  }
}

async function attach(host, busid) {
  setFooter('正在附加 ' + busid + '...');
  try {
    await api('/api/attach', { method: 'POST', body: JSON.stringify({ host, busid }) });
    toast('已附加设备 ' + busid);
    await loadPorts();
  } catch (e) { toast('附加失败: ' + e.message, 'error'); setFooter('附加失败: ' + e.message); }
}

async function detach(port) {
  setFooter('正在分离端口 ' + port + '...');
  try {
    await api('/api/detach', { method: 'POST', body: JSON.stringify({ port }) });
    toast('已分离端口 ' + port);
    await loadPorts();
  } catch (e) { toast('分离失败: ' + e.message, 'error'); setFooter('分离失败: ' + e.message); }
}

async function loadPorts() {
  try {
    const ports = await api('/api/ports');
    const tbody = $('portsTableBody');
    if (!ports || ports.length === 0) {
      tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无已附加设备</td></tr>';
      return;
    }
    tbody.innerHTML = ports.map(p =>
      '<tr>' +
      '<td class="dev-id">' + esc(p.index) + '</td>' +
      '<td class="dev-name">' + esc(p.name) + '</td>' +
      '<td class="dev-id">' + esc(p.remote) + '</td>' +
      '<td><button class="btn btn-sm btn-detach" onclick="detach(\'' + esc(p.index) + '\')">分离</button></td>' +
      '</tr>'
    ).join('');
  } catch (e) {
    $('portsTableBody').innerHTML = '<tr><td colspan="4" class="empty">加载失败: ' + esc(e.message) + '</td></tr>';
  }
}

// ---------- 心跳（仅浏览器模式使用；WebView2 模式由原生窗口关闭事件退出） ----------
function startHeartbeat() {
  const beat = () => fetch('/api/heartbeat', { method: 'POST' }).catch(() => {});
  beat();
  setInterval(beat, 2000);
  // 页面关闭/刷新时通知服务端。刷新后新页面心跳会取消退出，关闭窗口则真正退出。
  window.addEventListener('pagehide', () => {
    if (navigator.sendBeacon) {
      navigator.sendBeacon('/api/quit', '{}');
    } else {
      fetch('/api/quit', { method: 'POST', keepalive: true, headers: { 'Content-Type': 'application/json' }, body: '{}' }).catch(() => {});
    }
  });
}

// ---------- 初始化 ----------
async function init() {
  await loadStatus();
  await loadHostIPs();
  await loadDevices();
  await loadPorts();
}

document.addEventListener('DOMContentLoaded', () => {
  $('hostInput').addEventListener('keydown', e => {
    if (e.key === 'Enter') loadRemote();
  });
  // 支持 #client / #guide 深链（--tab 参数），直接定位到指定页签。
  const hashTab = (location.hash || '').replace('#', '');
  if (hashTab) {
    const t = document.querySelector('.tab[data-tab="' + hashTab + '"]');
    if (t) t.click();
  }
  startHeartbeat();
  init();
});
