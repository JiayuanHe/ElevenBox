<div align="center">

<img src="build/appicon-light.png" width="108" height="108" alt="ElevenBox Logo" />

# ElevenBox

**简单、好用、防断网的跨平台网络代理客户端（Windows & macOS）**

内置 `sing-box` 内核和国内分流规则集，支持订阅管理、按域名和进程分流、实时连接诊断与应用内更新。使用前需自行准备节点或订阅。

[![Latest Release](https://img.shields.io/github/v/release/JiayuanHe/ElevenBox?style=flat-square&color=10b981&label=Release)](https://github.com/JiayuanHe/ElevenBox/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/JiayuanHe/ElevenBox/total?style=flat-square&color=0ea5e9&label=Downloads)](https://github.com/JiayuanHe/ElevenBox/releases)
![Platform](https://img.shields.io/badge/Platform-Windows%20x64%20%7C%20macOS%20(arm64%20%2F%20amd64)-0ea5e9?style=flat-square)
![Core](https://img.shields.io/badge/Core-sing--box%201.11.4-10b981?style=flat-square)
![Stack](https://img.shields.io/badge/Stack-Go%20%2B%20Wails%20%2B%20React-6366f1?style=flat-square)
![License](https://img.shields.io/badge/License-MIT-slate?style=flat-square)

[界面预览](#-界面预览所见即所得) · [核心亮点](#-为什么选择-elevenbox) · [三步上手](#-三步极速上手) · [功能清单](#-核心功能一览) · [常见问题](#-常见问题faq) · [本地编译](#-本地开发与自行编译)

<br />

<img src="docs/screenshots/dashboard-light.png" width="900" alt="ElevenBox 一键总览界面预览" />

</div>

---

## ✨ 界面预览（所见即所得）

### 白天瓷白 & 深邃夜幕双主题

日常清爽瓷白、夜间护眼深邃夜幕一键切换，Windows 任务栏/托盘与 macOS 顶部菜单栏图标随主题同步联动；顶部常驻 **网络健康** 状态灯与 **一键网络急救** 按钮。

<table>
  <tr>
    <td width="50%" align="center">
      <b>纯净瓷白（白天模式）</b><br />
      <img src="docs/screenshots/dashboard-light.png" alt="ElevenBox 白天模式" />
    </td>
    <td width="50%" align="center">
      <b>深邃夜幕（夜晚模式）</b><br />
      <img src="docs/screenshots/dashboard-dark.png" alt="ElevenBox 夜晚模式" />
    </td>
  </tr>
</table>

### 节点管理、套餐余量与双维精准测速

支持一键导入多格式订阅，自动解析套餐剩余流量与到期时间；支持 **极速测延迟** 与 **TUN 零双跳真测网速（MB/s）**、关键词搜索、按延迟/网速排序及星标置顶收藏。

<div align="center">
  <img src="docs/screenshots/nodes.png" width="860" alt="ElevenBox 节点与订阅管理" />
</div>

### 零 JSON 可视化智能分流 & 进程级代理

无需手写任何 JSON！支持 **「默认走代理（大厂直连）」** 与 **「默认直连（仅黑名单走代理）」** 双策略，内置 `geosite-cn` + `geoip-cn` 全量规则集，支持读取运行中软件一键添加进程规则，并提供随时可用的 **分流走向测试器**。

<div align="center">
  <img src="docs/screenshots/routing.png" width="860" alt="ElevenBox 可视化智能分流" />
</div>

### 实时活跃连接透视 & 一键快捷分流

在活跃连接列表中查看目标地址、出站节点与流量。点击 **`+白名单`** 或 **`+黑名单`** 可以添加规则。连接期间保存规则会重启内核，可能中断下载或远程会话。

<div align="center">
  <img src="docs/screenshots/monitor.png" width="860" alt="ElevenBox 实时诊断与快捷分流" />
</div>

---

## 🎯 为什么选择 ElevenBox？

**[下载最新正式版](https://github.com/JiayuanHe/ElevenBox/releases/latest)** · [下载预发布版](https://github.com/JiayuanHe/ElevenBox/releases/tag/release-latest)

**v0.5.0 更新**

- **实时诊断** 可按全部、活跃或失败筛选，悬停暂停刷新，移开恢复。展开连接可查看详情，有有效域名或 IP 时可快捷加入白名单或黑名单。Windows 缓存进程图标。失败与 DNS 记录来自能识别的内核日志，覆盖范围有限。
- **连接状态** 按来源显示告警，设置中可查看实际端口和运行内核。连接后经当前代理端口异步探测出口地区和 IP，默认遮盖 IP，可关闭自动探测。仅直连时显示直连线路的出口。
- **测速与导入** 延迟和网速结果逐项显示，可随时取消。单行输入框粘贴多行会自动展开。通过 `elevenbox://` 唤起客户端后需确认导入，是否关联 `clash://` 等协议由你选择。
- **流量去向** 在三年本地历史中查看代理、直连及未归属占比，按应用、域名或节点查看近似 Top 10。旧记录没有明细时只显示总量。
- **桌面操作** 窗口隐藏、最小化及 Windows 锁屏、休眠时减少界面刷新。Windows 全局快捷键可开关代理、循环切换分流模式。macOS 暂无原生全局快捷键。
- **备份与恢复** 换机可导出完整备份，按需包含流量历史。**完整备份含凭据，请勿分享。** 分享规则请导出脱敏模板。恢复前先预览并确认，独立恢复事务会自动备份当前状态，失败时回滚。
- **外观** 瓷白和夜幕双主题提供五组符合 WCAG AA 对比度要求的强调色预设。减少动效可跟随系统或手动开关。

**v0.4.9** 改进订阅及配置预览的凭据保护、数据目录切换、设置保存和批量刷新结果提示。

**v0.4.8** 允许在检测到其他代理时自行选择如何开启 TUN。macOS 支持从 Dock 退出到后台，并常驻顶部菜单栏。

预发布包包含 Windows x64 单文件和便携压缩包，以及 Apple Silicon 和 Intel Mac 的 DMG、ZIP。下载后可与同一发布页的 `SHA256SUMS.txt` 核对。预发布通道会随 `release` 分支更新。

如已安装版本号更高的测试包，请先备份配置，退出客户端后手动替换应用。在线更新不会自动降级。已安装旧版 TUN 服务的用户请进入「安全与设置」选择「修复/重装服务」并确认系统授权。

| 使用场景 | 操作与效果 |
| :--- | :--- |
| 安装麻烦，还要自己找并下载内核与更新 | **内置内核免配置 + 应用内热更新**：已内置 `sing-box 1.11.4` 内核与全量国内规则集，Windows 单文件双击即用、macOS 拖入应用程序即用；内置 GitHub Releases 自动检查、SHA-256 校验与一键热更新重启 |
| 切换节点或分流模式 | 预发布版优先通过本地 Clash API 切换。切换到未加载的节点或 API 调用失败时，客户端会尝试重新连接。 |
| 百度等国内大厂常误走代理，规则难配 | **开箱即用智能分流 + 仅黑名单模式**：内置官方 `geosite-cn` + `geoip-cn` 全量规则集；支持按域名/IP/运行中进程精细分流，还支持「默认直连 · 仅黑名单走代理」轻量化策略 |
| 选择接管方式 | 日常浏览可用系统代理。对于忽略系统代理的应用，可选择 TUN。请先阅读下方的权限说明。 |
| 开启 TUN 时测速双重封装、测不准真实网速 | **TUN 零双跳双维精准测速**：测速引擎自动绕过本机 TUN 虚拟网卡，采用 2 轮最小 RTT 测延迟 + 跳过 TCP 慢启动的稳态窗口流式测出真实带宽（MB/s） |
| 订阅余量看不见、节点多了找不到 | **套餐余量直显 + 搜索排序收藏**：自动解析 `Subscription-Userinfo` 展示剩余流量进度条与到期日；支持节点搜索、按延迟/网速排序、星标置顶收藏及每日后台自动刷新订阅 |

---

## 🚀 三步极速上手

1. **下载运行**：
   - **Windows x64**：从 [Releases 最新版](https://github.com/JiayuanHe/ElevenBox/releases/latest) 下载单文件免安装版 `ElevenBox.exe`，双击直接打开。
   - **macOS** 用户可在「关于本机」查看芯片类型。Apple Silicon 选择 `ElevenBox-macOS-arm64.dmg`，Intel 选择 `ElevenBox-macOS-amd64.dmg`。打开磁盘映像后将 `ElevenBox.app` 拖入「应用程序」。当前构建仅使用临时签名，未经过 Apple 公证。
2. **导入节点**：进入 **「节点与订阅」**，粘贴你的订阅链接（或 `vless://`、`vmess://`、`trojan://`、`ss://`、`hy2://` 分享链接），可选填分组备注后点击 **导入**。
3. **一键开启**：回到 **「一键总览」**，默认已选好 **智能分流 + 系统代理**，点击中心电源按钮即可启动连接。

---

## 📦 核心功能一览

### 1. 节点、订阅与套餐余量
- **全协议智能订阅解析**：采用 `Clash Meta` 优先 + 多客户端 UA 自动回退，完整解析 VLESS / Reality / Hysteria2 / VMess / Trojan / Shadowsocks、Clash YAML（含 `proxy-providers` 嵌套订阅）、sing-box JSON 与 Base64 链接。
- **订阅流量与到期提示**：自动解析订阅服务端返回的 `Subscription-Userinfo` 响应头，在分组栏直观展示已用/剩余流量进度条与到期日期。
- **高效节点检索与管理**：支持节点关键词搜索、按**默认 / 延迟最低 / 网速最快**排序、**星标置顶收藏**（刷新订阅自动保留收藏与测速结果），支持查看/一键复制/编辑分组订阅链接、分组重命名、单组刷新、一键「刷新全部订阅」及每日后台自动更新过期订阅。

### 2. 双维精准测速（TUN 零双跳）
- **极速测延迟**：单实例并发建立真实代理隧道，跳过握手慢启动，采用 2 轮最小 RTT 测出真实端到端延迟。
- **真测网速**：自动将本机测速进程与节点出口加入 TUN 绕过路由，杜绝二次封装失真，流式采样稳态窗口测出真实下载速度（MB/s）。

### 3. 可视化智能分流与进程选择
- **智能分流 / 全局代理 / 仅直连** 三档一键切换，内置官方 `geosite-cn` + `geoip-cn` 全量规则集及可搜索的内置大厂直连名单查看器。
- **双默认策略**：支持「默认走代理（白名单与国内直连）」和「默认直连（仅黑名单里的域名/IP/进程走代理）」。
- **自定义规则** 支持域名、IP 和进程匹配。「检测分流结果」根据配置推算域名的走向。确认实际出站时，请在「实时诊断」中查看新建连接。

### 4. 实时诊断与快捷分流
- **活跃连接透视**：实时查看每个连接的目标域名、命中的分流规则、出站节点与流量，支持关键词即时搜索。
- **一键快捷分流** 可在活跃连接行点击 **`+白名单`** 或 **`+黑名单`**。保存规则后，已连接的客户端会重启内核。
- **运行日志过滤**：支持按 `全部 / INFO / WARN / ERROR` 分级筛选运行日志，并支持一键复制便于排查问题。

### 5. 多周期流量统计与防断网护航
- **节点与分流模式热切换（v0.4.6）** 切换已加载的节点或分流模式时，客户端会读取内核状态确认结果。新连接使用新的选择，已有连接可以继续使用原出口。节点未加载或切换失败时会尝试重新连接，可能中断已有连接。
- **分流优先级** 「仅直连」跳过自定义代理和拦截规则。「全局代理」保留自定义直连和拦截规则。「智能分流」按自定义规则、内置规则及所选默认策略处理。节点地址、防循环和局域网安全规则优先。
- **TUN 后台服务** Windows 服务通过受限命名管道通信，macOS LaunchDaemon 通过 Unix 套接字通信。服务使用随应用提供的内核和规则集，不接受自定义内核路径。安装或升级服务时需要系统授权，服务可用后可从普通权限的客户端启动 TUN。
- **系统代理恢复** 接管前备份原设置到用户目录下的 `.elevenbox/proxy-restore.json`。断开或下次启动时，核对当前代理地址后再恢复。Windows 遇到混合第三方地址会保留现状，macOS 按网络服务和协议检查。认证代理等无法安全备份的配置可能无法接管。
- **本地接口** Clash API 仅监听本机回环地址，每次连接生成新的 Bearer 令牌。
- **3 年本地流量统计**：支持按 **近 7 天 / 本月 / 上个月 / 本季度 / 上季度 / 本年** 与 **全部 / 指定订阅分组** 交叉查看历史上传、下载与合计流量，支持单独删除清空某一分组的流量记录。
- **自动故障转移** 检测到当前节点持续异常时，客户端会尝试测速并切换到备用节点。
- **防断网护航 + 网络急救**：顶部栏实时以绿/红状态色展示网络健康状态；启动连通性自检失败自动回滚系统代理；随时点击「网络急救」清理残留代理并刷新 DNS。

### 6. 原生跨平台桌面体验与局域网共享
- **GitHub 一键在线更新**：自动检测新版 Release，展示更新日志，下载后自动完成 SHA-256 哈希校验并原地热替换重启（支持 Windows `.exe` 与 macOS `.app`）。
- **局域网共享代理（Allow LAN）**：在「安全与设置」中一键开启，自动识别并展示本机局域网 `IP:Port` 及复制按钮，方便手机、平板或游戏机共享代理。
- **双主题 & 托盘/菜单栏静默运行**：清爽瓷白 / 深邃夜幕双主题一键切换；关闭窗口自动缩小到 Windows 系统托盘或 macOS 顶部菜单栏后台运行，支持开机自启、启动自动连接与单实例保护。

---

## ❓ 常见问题（FAQ）

<details>
<summary><b>1.「系统代理」和「TUN 全局接管」应该怎么选？</b></summary>

两种接管方式可按应用需求选择。
- **系统代理** 适用于遵循系统代理设置的软件。已有公司代理或抓包工具配置时，请先记录代理地址和绕过列表，避免同时使用多个工具修改系统设置。
- **TUN 全局接管** 通过虚拟网卡处理流量，适用于部分终端程序和游戏。首次开启或更新后台服务时需要系统授权，服务就绪后可使用「启动自动连接」。

手动连接时，若检测到其他代理内核，请核对提示中的进程名、PID 和路径。可以保留进程尝试开启 TUN、确认关闭列出的进程后开启，或取消操作。选择关闭会中断对应的连接。开机自动连接不会关闭第三方进程。

删除应用文件后，进程仍可能继续运行。如果关闭后又出现新的 PID，请从原代理应用中关闭 TUN、后台服务或开机自启。macOS 上的其他系统服务也可能使用 `utun`，无需删除这些网卡。

</details>

<details>
<summary><b>macOS 如何在后台运行、重新打开窗口或彻底退出？</b></summary>

关闭窗口、按 ⌘Q 或在 Dock 选择「退出」会隐藏主窗口和 Dock 图标，保留当前连接。左键、Control+左键或右键单击顶部菜单栏的 ElevenBox 图标均会展开原生菜单，可在菜单中开启或断开代理、选择「显示 ElevenBox 主窗口」恢复窗口和 Dock 图标，或选择「彻底退出 ElevenBox」断开连接并结束应用。单击图标本身不会直接开关代理。

</details>

<details>
<summary><b>2. 百度、微信、淘宝等国内网站会走代理吗？</b></summary>

在默认的 **「智能分流」** 模式下**不会**。ElevenBox 内置了官方 `geosite-cn` + `geoip-cn` 规则集与国内大厂域名列表，国内主流网站和大陆 IP 会自动直连不绕路。如果遇到个别网站走错线路，可以在「实时诊断」活跃连接列表中直接点击 `+白名单` 或 `+黑名单` 一键修正。

</details>

<details>
<summary><b>3. 万一遇到节点失效或异常断网怎么办？</b></summary>

- **节点失效**：默认已开启「节点掉线自动故障转移」，后台检测到连续异常会自动测速并切换到最快的备用节点。
- **网络异常** 请先断开连接并检查系统代理。如确认需要清理残留设置，再点击「网络急救」。此操作会停止内核、强制关闭系统代理并刷新 DNS 缓存，也会影响其他工具设置的代理。

</details>

<details>
<summary><b>4. 如何让同一 Wi-Fi 下的手机或平板共享 ElevenBox 代理？</b></summary>

进入 **「安全与设置」**，打开 **「允许局域网共享代理（Allow LAN）」**，界面会直接显示本机的局域网代理地址（如 `192.168.x.x:7890`）。复制后在手机/平板的 Wi-Fi HTTP 代理设置中填入对应的主机 IP 和端口即可（如被系统防火墙拦截，请放行 ElevenBox 的专用网络访问）。

</details>

<details>
<summary><b>5. 如何升级到新版本？节点和历史流量会丢失吗？</b></summary>

升级通常会保留本地数据。默认配置文件位于 Windows 的 `%USERPROFILE%\.elevenbox\state.json` 或 macOS 的 `~/.elevenbox/state.json`。如果迁移过数据，请以设置页显示的目录为准。建议升级前备份该目录，再到「安全与设置」中检查更新。

</details>

---

## 🛠 本地开发与自行编译

### 环境要求
- **Go 1.23+**
- **Node.js 22**（与发布工作流一致）

### 预览前端界面
```bash
cd frontend
npm ci
npm run dev
```

### 编译 Windows 单文件免安装版（零 CGO）
```powershell
cd frontend
npm ci
npm run build
cd ..

go test -v ./...
go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --out rsrc --arch amd64
$env:CGO_ENABLED = "0"
go build -tags desktop,production -ldflags "-w -s -H windowsgui" -o dist/ElevenBox.exe .
```

### 编译 macOS `.app` / `.dmg` 安装包（需在 macOS 上执行）
```bash
cd frontend
npm ci
npm run build
cd ..

go test -v ./...
# Apple Silicon (arm64) 或 Intel (amd64)
bash build/macos/build-mac.sh arm64
bash build/macos/build-mac.sh amd64
```

---

## 免责声明与许可

- **开源许可**：本项目基于 [MIT License](LICENSE) 开源，底层网络能力由 [sing-box](https://github.com/SagerNet/sing-box) 提供，桌面框架采用 [Wails](https://wails.io/)。
- **学习与技术交流定位**：本项目仅作为 Go + Wails + React 跨平台桌面开发实践、网络分流规则可视化与网络调试学习工具开源，**不包含、不内置、不提供、也不推荐任何代理节点或网络转发服务**。
- **合规使用要求**：请严格遵守中华人民共和国及使用者所在国家/地区的全部法律法规（包括但不限于《中华人民共和国网络安全法》等相关规定）。**严禁将本项目用于任何违反法律法规、危害网络与信息安全或未经授权的跨境访问等用途。**
- **责任自负**：任何个人或组织下载、编译、修改或使用本项目所产生的一切直接或间接后果及法律责任，均由使用者自行承担，项目作者及贡献者不承担任何责任。如不同意上述条款，请立即停止使用并删除本项目相关文件。
