# ElevenBox

一款更现代、更稳定、开箱即用的桌面网络代理客户端（基于 **Wails v2 + Go + React + sing-box**，首版已支持 Windows 单文件全能免安装）。

## 核心特性

- **单文件免安装，内置内核**：直接将 `sing-box 1.11.4` 压缩内嵌进单一 `ElevenBox.exe`（约 22 MB），发给任何人双击即用，无需额外目录或下载内核。
- **一键开启，清晰二选一**：首屏极简大开关，将 **系统代理（日常推荐）** 与 **TUN 全局接管（全部应用）** 做成直观二选一模式，并内置管理员权限检测与一键 UAC 提权重启。
- **防断网 TUN 护航（Watchdog & Recovery）**：
  - 启动前自动检测冲突的第三方代理内核及活跃 TUN 虚拟网卡；
  - 动态分配无冲突 TUN 网卡名与独立避让子网，TUN 模式下自动采用直连 IP-DoH 避免 Windows DNS 回环死锁；
  - 启动后自动执行连通性自检，异常或内核崩溃时自动回滚网络配置，并提供「一键网络急救」。
- **多协议订阅与分组管理**：支持 `/auto` 订阅 URL、Clash `proxy-providers` 递归拉取、sing-box JSON、Base64 及 `vless://` / `vmess://` / `trojan://` / `ss://` / `hy2://` 分享链接；支持分组备注、按组筛选、分组一键刷新订阅、改名与整组删除。
- **精准测延迟 + 真实测网速**：单实例批量 `sing-box` 并发测试，通过 HTTPS CONNECT 持久隧道二次采样测真实端到端 RTT，并支持 1.8 秒流式真实下载带宽采样及按组测速。
- **可视化智能分流**：提供「智能分流 / 全局代理 / 仅直连」三档模式与可视化白名单/黑名单/广告拦截规则管理，彻底告别手写 JSON。
- **系统托盘与开机自启**：关闭窗口自动驻留 Windows 右下角系统托盘（右键支持切换代理、网络急救与真正退出），默认开启开机自启与启动自动连接（可在设置中随时关闭），并内置单实例防双开唤醒。

## 本地开发与构建

### 1. 环境要求
- **Go 1.23+**
- **Node.js 20+**

### 2. 仅预览前端界面
```bash
cd frontend
npm install
npm run build
npm run dev
```

### 3. 编译 Windows 单文件免安装版（零 CGO）
```powershell
cd frontend && npm install && npm run build && cd ..
go test ./...
$env:CGO_ENABLED="0"
go build -tags desktop,production -ldflags "-w -s -H windowsgui" -o dist/ElevenBox.exe .
```
