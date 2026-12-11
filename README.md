<div align="center">

<img src="build/appicon-light.png" width="112" height="112" alt="ElevenBox Logo" />

# ElevenBox

**简单、好用、防断网的现代桌面网络代理客户端**

告别繁琐的 JSON 配置、陈旧的界面与容易断网的 TUN 设置，单文件免安装，双击即用，内置一键在线更新。

[![Latest Release](https://img.shields.io/github/v/release/JiayuanHe/ElevenBox?style=flat-square&color=10b981&label=Release)](https://github.com/JiayuanHe/ElevenBox/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/JiayuanHe/ElevenBox/total?style=flat-square&color=0ea5e9&label=Downloads)](https://github.com/JiayuanHe/ElevenBox/releases)
![Platform](https://img.shields.io/badge/Platform-Windows%20x64%20%7C%20macOS%20(arm64%20%2F%20amd64)-0ea5e9?style=flat-square)
![Core](https://img.shields.io/badge/Core-sing--box%201.11.4-10b981?style=flat-square)
![Stack](https://img.shields.io/badge/Stack-Go%20%2B%20Wails%20%2B%20React-6366f1?style=flat-square)
![License](https://img.shields.io/badge/License-MIT-slate?style=flat-square)

</div>

---

## 为什么选择 ElevenBox？

很多传统代理软件功能虽强，但对日常使用来说门槛太高：配置复杂、分流规则难写、UI 杂乱、开 TUN 经常断网、测速也不准确。**ElevenBox 专注一件事——把代理客户端做到足够简单、稳定、好看。**

| 传统客户端常见痛点 | ElevenBox 的做法 |
| :--- | :--- |
| 安装麻烦，还要自己找并下载内核与更新 | **单文件免安装 + 内置自动更新**：内置 `sing-box` 内核与全量国内规则集，仅需一个 `ElevenBox.exe` 双击即用；内置 GitHub Releases 自动检查更新、SHA-256 校验与一键无缝热更新 |
| 使用步骤繁琐，节点掉线只能手动切 | **首屏一键开关 + 自动故障转移**：导入订阅点一下即可连接；后台自动保活，节点持续异常时自动探测并无缝切换至最快备用节点 |
| 百度等国内大厂常误走代理，白/黑名单难配 | **开箱即用智能分流 + 实时快捷加规则**：内置官方 `geosite-cn` + `geoip-cn` 全量规则集，国内网站自动直连；支持可视化白/黑名单搜索管理，还能在实时连接列表里一键「+白名单 / +黑名单」 |
| 系统代理和 TUN 傻傻分不清，开 TUN 易断网 | **清晰二选一 + 防断网护航**：日常选「系统代理」，终端/游戏选「TUN 全局接管」（内置一键管理员提权）；顶栏绿/红双态健康指示、冲突检测、自检失败自动回滚与右上角「网络急救」 |
| 开启 TUN 时测速双重封装、测不准真实网速 | **TUN 零双跳双维精准测速**：测速引擎自动绕过本机 TUN 虚拟网卡，采用 2 轮最小 RTT 测延迟 + 跳过 TCP 慢启动的稳态窗口流式测出真实带宽（MB/s） |
| 订阅余量看不见、节点多了找不到 | **套餐余量直显 + 搜索排序收藏**：自动解析 `Subscription-Userinfo` 展示剩余流量进度条与到期日；支持节点搜索、按延迟/网速排序、星标置顶收藏及每日后台自动刷新订阅 |

---

## 三步极速上手

1. **下载运行**：
   - **Windows**：从 [Releases 最新版](https://github.com/JiayuanHe/ElevenBox/releases/latest) 下载单文件免安装版 `ElevenBox.exe`，双击直接打开。
   - **macOS**：下载对应芯片版本的 `ElevenBox-macOS-arm64.dmg`（Apple Silicon M 系列）或 `ElevenBox-macOS-amd64.dmg`（Intel），打开后将 `ElevenBox.app` 拖入 **「应用程序」**（如首次打开提示未公证拦截，可在终端执行一次 `xattr -cr /Applications/ElevenBox.app`）。
2. **导入节点**：进入 **「节点与订阅」**，粘贴你的订阅链接（或 `vless://`、`vmess://`、`trojan://`、`ss://`、`hy2://` 分享链接），可选填分组备注后点击 **导入**。
3. **一键开启**：回到 **「一键总览」**，默认已选好 **智能分流 + 系统代理**，点击中心电源按钮即可启动连接。

---

## 核心功能一览

### 1. 节点、订阅与套餐余量
- **全协议智能订阅解析**：采用 `Clash Meta` 优先 + 多客户端 UA 自动回退，完整解析 VLESS / Reality / Hysteria2 / VMess / Trojan / Shadowsocks、Clash YAML（含 `proxy-providers` 嵌套订阅）、sing-box JSON 与 Base64 链接。
- **订阅流量与到期提示**：自动解析订阅服务端返回的 `Subscription-Userinfo` 响应头，在分组栏直观展示已用/剩余流量进度条与到期日期。
- **高效节点检索与管理**：支持节点关键词搜索、按**默认 / 延迟最低 / 网速最快**排序、**星标置顶收藏**（刷新订阅自动保留收藏与测速结果），支持查看/一键复制/编辑分组订阅链接、分组重命名、单组刷新、一键「刷新全部订阅」及每日后台自动更新过期订阅。

### 2. 双维精准测速（TUN 零双跳）
- **极速测延迟**：单实例并发建立真实代理隧道，跳过握手慢启动，采用 2 轮最小 RTT 测出真实端到端延迟。
- **真测网速**：自动将本机测速进程与节点出口加入 TUN 绕过路由，杜绝二次封装失真，流式采样稳态窗口测出真实下载速度（MB/s）。

### 3. 可视化智能分流
- **智能分流 / 全局代理 / 仅直连** 三档一键切换，内置官方 `geosite-cn` + `geoip-cn` 全量规则集。
- **白名单（直连） / 黑名单（代理） / 屏蔽拦截** 最高优先级，支持粘贴完整网址自动提取域名、关键词搜索已有规则，并内置「**检测分流结果**」随时验证任意域名或 IP 的实际走向。

### 4. 实时诊断与快捷分流
- **活跃连接透视**：实时查看每个连接的目标域名、命中的分流规则、出站节点与流量，支持关键词即时搜索。
- **一键快捷分流**：任意活跃连接行右侧直接点击 **`+白名单`** 或 **`+黑名单`**，立即写入规则并热重载生效。
- **运行日志过滤**：支持按 `全部 / INFO / WARN / ERROR` 分级筛选运行日志，并支持一键复制便于排查问题。

### 5. 多周期流量统计与防断网护航
- **3 年本地流量统计**：支持按 **近 7 天 / 本月 / 上个月 / 本季度 / 上季度 / 本年** 与 **全部 / 指定订阅分组** 交叉查看历史上传、下载与合计流量，支持单独删除清空某一分组的流量记录。
- **自动故障转移（Auto-Failover）**：连接期间后台低开销巡检，检测到当前节点持续异常时自动探测并无缝切换至最快备用节点（优先同组）。
- **防断网护航 + 网络急救**：顶部栏实时以绿/红状态色展示网络健康状态；启动连通性自检失败自动回滚系统代理；随时点击「网络急救」清理残留代理并刷新 DNS。

### 6. 贴心桌面体验与局域网共享
- **GitHub 一键在线更新**：自动检测新版 Release，展示更新日志，下载后自动完成 SHA-256 哈希校验并原地热替换重启。
- **局域网共享代理（Allow LAN）**：在「安全与设置」中一键开启，自动识别并展示本机局域网 `IP:Port` 及复制按钮，方便手机、平板或游戏机共享代理。
- **双主题 & 托盘静默运行**：清爽瓷白 / 深邃夜幕双主题一键切换；关闭窗口自动缩小到 Windows 系统托盘后台运行，支持开机自启、启动自动连接与单实例保护。

---

## 常见问题（FAQ）

<details>
<summary><b>1.「系统代理」和「TUN 全局接管」应该怎么选？</b></summary>

两者**二选一**即可，无需同时开启：
- **系统代理（日常推荐）**：接管浏览器和绝大多数常用桌面软件，无需管理员权限、最轻量稳定。
- **TUN 全局接管（全部应用）**：通过虚拟网卡接管系统全部流量（适合命令行终端、游戏或不走系统代理的软件），需要管理员权限（界面提供一键「以管理员重启」）。开启 TUN 前请先关闭电脑上其他代理软件的 TUN 模式，避免虚拟网卡冲突。

</details>

<details>
<summary><b>2. 百度、微信、淘宝等国内网站会走代理吗？</b></summary>

在默认的 **「智能分流」** 模式下**不会**。ElevenBox 内置了官方 `geosite-cn` + `geoip-cn` 规则集与国内大厂域名列表，国内主流网站和大陆 IP 会自动直连不绕路。如果遇到个别网站走错线路，可以在「实时诊断」活跃连接列表中直接点击 `+白名单` 或 `+黑名单` 一键修正。

</details>

<details>
<summary><b>3. 万一遇到节点失效或异常断网怎么办？</b></summary>

- **节点失效**：默认已开启「节点掉线自动故障转移」，后台检测到连续异常会自动测速并切换到最快的备用节点。
- **网络异常**：如果因外部网络切换或异常断电导致网页打不开，点击主界面右上角或设置页中的 **「网络急救」**，即可一键停止内核、清除残留系统代理并刷新 DNS 缓存。

</details>

<details>
<summary><b>4. 如何让同一 Wi-Fi 下的手机或平板共享 ElevenBox 代理？</b></summary>

进入 **「安全与设置」**，打开 **「允许局域网共享代理（Allow LAN）」**，界面会直接显示本机的局域网代理地址（如 `192.168.x.x:7890`）。复制后在手机/平板的 Wi-Fi HTTP 代理设置中填入对应的主机 IP 和端口即可（如被 Windows 防火墙拦截，请放行 ElevenBox 的专用网络访问）。

</details>

<details>
<summary><b>5. 如何升级到新版本？节点和历史流量会丢失吗？</b></summary>

完全不会丢失！所有节点、分组、规则与 3 年历史流量均保存在 `%USERPROFILE%\.elevenbox\state.json`。在 **「安全与设置」** 中点击 **「检查更新」→「立即下载并更新」** 即可自动完成升级；也可以直接从 Releases 下载新版 `ElevenBox.exe` 覆盖原文件。

</details>

---

## 本地开发与自行编译

### 环境要求
- **Go 1.23+**
- **Node.js 20+**

### 预览前端界面
```bash
cd frontend
npm install
npm run dev
```

### 编译 Windows 单文件免安装版（零 CGO）
```powershell
cd frontend
npm install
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
npm install
npm run build
cd ..

go test -v ./...
# Apple Silicon (arm64) 或 Intel (amd64)
bash build/macos/build-mac.sh arm64
```

---

## 免责声明与许可

- **开源许可**：本项目基于 [MIT License](LICENSE) 开源，底层网络能力由 [sing-box](https://github.com/SagerNet/sing-box) 提供，桌面框架采用 [Wails](https://wails.io/)。
- **学习与技术交流定位**：本项目仅作为 Go + Wails + React 跨平台桌面开发实践、网络分流规则可视化与网络调试学习工具开源，**不包含、不内置、不提供、也不推荐任何代理节点或网络转发服务**。
- **合规使用要求**：请严格遵守中华人民共和国及使用者所在国家/地区的全部法律法规（包括但不限于《中华人民共和国网络安全法》等相关规定）。**严禁将本项目用于任何违反法律法规、危害网络与信息安全或未经授权的跨境访问等用途。**
- **责任自负**：任何个人或组织下载、编译、修改或使用本项目所产生的一切直接或间接后果及法律责任，均由使用者自行承担，项目作者及贡献者不承担任何责任。如不同意上述条款，请立即停止使用并删除本项目相关文件。
