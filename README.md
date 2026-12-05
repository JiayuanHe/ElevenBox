<div align="center">

<img src="build/appicon-light.png" width="112" height="112" alt="ElevenBox Logo" />

# ElevenBox

**简单、好用、防断网的现代桌面网络代理客户端**

告别繁琐的 JSON 配置、陈旧的界面与容易断网的 TUN 设置，单文件免安装，双击即用。

![Platform](https://img.shields.io/badge/Platform-Windows%20x64-0ea5e9?style=flat-square)
![Core](https://img.shields.io/badge/Core-sing--box%201.11.4-10b981?style=flat-square)
![Stack](https://img.shields.io/badge/Stack-Go%20%2B%20Wails%20%2B%20React-6366f1?style=flat-square)
![License](https://img.shields.io/badge/License-MIT-slate?style=flat-square)

</div>

---

## 为什么选择 ElevenBox？

很多传统代理软件功能虽强，但对日常使用来说门槛太高：配置复杂、分流规则难写、UI 杂乱、开 TUN 经常断网。**ElevenBox 专注一件事——把代理软件做到足够简单、稳定、好看。**

| 传统客户端常见痛点 | ElevenBox 的做法 |
| :--- | :--- |
| 安装麻烦，还要自己找并下载内核 | **单文件全能免安装**：内置 `sing-box` 内核与全量国内规则集，仅需一个 `ElevenBox.exe`（约 22 MB），发给任何人双击即用 |
| 使用步骤繁琐，没有一键开启 | **首屏极简大开关**：导入订阅后点一下即可安全上网，支持自动优选最快节点 |
| 百度等国内大厂常误走代理，白/黑名单难配 | **开箱即用智能分流**：内置官方 `geosite-cn` + `geoip-cn` 全量规则集，国内网站与大陆 IP 自动直连；可视化白名单/黑名单一键增删并支持实时检测走向 |
| 系统代理和 TUN 傻傻分不清 | **清晰二选一**：日常选「系统代理」，终端/游戏全局加速选「TUN 全局接管」，内置一键管理员提权重启 |
| TUN 模式容易冲突断网、退出后上不了网 | **防断网护航 + 网络急救**：自动检测第三方冲突代理/虚拟网卡、动态无冲突子网、启动自检失败自动回滚、右上角随时「一键网络急救」 |
| 延迟测不准、只看 Ping 不知道网速 | **双维精准测速**：HTTPS 持久隧道二次采样测真实 RTT 延迟，同时支持按组流式测出真实下载网速（MB/s） |

---

## 三步极速上手

1. **下载运行**：从右侧 [Releases](https://github.com/JiayuanHe/ElevenBox/releases) 下载单文件免安装版 `ElevenBox.exe`，双击直接打开（无需安装，无需额外文件夹）。
2. **导入节点**：进入 **「节点与订阅」**，粘贴你的订阅链接（或 `vless://`、`vmess://`、`trojan://`、`ss://`、`hy2://` 分享链接），可选填分组备注后点击 **导入**。
3. **一键开启**：回到 **「一键总览」**，默认已选好 **智能分流 + 系统代理**，点击中心电源按钮即可上网。

---

## 核心功能一览

- **多协议 & 智能订阅解析**：兼容 `/auto` 动态订阅、Clash YAML（含 `proxy-providers` 嵌套订阅）、sing-box JSON、Base64 及主流单节点分享链接。
- **分组订阅管理**：支持自定义分组备注、按分组筛选节点、一键刷新分组订阅、重命名与整组删除。
- **极速测延迟 + 真测网速**：
  - **极速测延迟**：单实例并发探测全部或当前分组节点的真实端到端 RTT；
  - **真测网速**：流式采样测出每个可用节点的真实下载带宽（MB/s），轻松挑出最快线路。
- **可视化智能分流**：
  - **智能分流 / 全局代理 / 仅直连** 三档一键切换；
  - **白名单（直连不走代理）** 与 **黑名单（强制走代理）** 最高优先级，支持直接粘贴完整网址自动提取域名；
  - 内置「**检测分流结果**」输入框，随时验证任意网站走直连还是代理。
- **实时诊断面板**：直观查看当前活跃连接、命中的分流规则、出站策略以及实时上下行流量波形图。
- **贴心桌面体验**：
  - 点击窗口右上角 `×` 自动缩小到 **Windows 右下角系统托盘**后台稳定运行（托盘右键支持切换代理、网络急救与真正退出）；
  - 默认开启 **开机自动启动**（静默驻留托盘）与 **启动自动连接**，均可在「安全与设置」中随时关闭；
  - 内置单实例保护，防止误双击多开。

---

## 常见问题（FAQ）

<details>
<summary><b>1.「系统代理」和「TUN 全局接管」应该怎么选？</b></summary>

两者**二选一**即可，无需同时开启：
- **系统代理（日常推荐）**：接管浏览器和绝大多数常用桌面软件，无需管理员权限、最轻量稳定。
- **TUN 全局接管（全部应用）**：通过虚拟网卡接管系统全部流量（适合命令行终端、游戏或不走系统代理的软件），需要管理员权限（界面提供一键「以管理员重启」）。开启 TUN 前请先关闭电脑上其他代理软件（如 v2rayN / Clash）的 TUN 模式，避免虚拟网卡冲突。

</details>

<details>
<summary><b>2. 百度、微信、淘宝等国内网站会走代理吗？</b></summary>

在默认的 **「智能分流」** 模式下**不会**。ElevenBox 内置了官方 `geosite-cn` + `geoip-cn` 规则集与国内大厂域名列表，国内主流网站和大陆 IP 会自动直连不绕路。你也可以在「可视化分流」页面输入任意网址直接测试它的分流走向。

</details>

<details>
<summary><b>3. 万一遇到异常断网怎么办？</b></summary>

ElevenBox 内置启动后连通性自检与异常自动回滚机制。如果因意外断电或外部网络变化导致网页打不开，点击主界面右上角或设置页中的 **「网络急救」**，即可一键停止内核、清除残留系统代理并刷新 DNS 缓存。

</details>

<details>
<summary><b>4. 软件的节点和配置保存在哪里？</b></summary>

所有配置保存在当前用户目录 `%USERPROFILE%\.elevenbox\state.json` 中。以后直接替换新版 `ElevenBox.exe` 升级时，已导入的节点、分组和分流规则都会自动保留不丢失。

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

go test ./...
$env:CGO_ENABLED = "0"
go build -tags desktop,production -ldflags "-w -s -H windowsgui" -o dist/ElevenBox.exe .
```

---

## 声明与许可

- 本项目基于 [MIT License](LICENSE) 开源，底层代理能力由 [sing-box](https://github.com/SagerNet/sing-box) 提供，桌面框架采用 [Wails](https://wails.io/)。
- 本项目仅作为网络代理客户端与网络调试学习工具提供，不包含任何代理节点服务；请使用者严格遵守所在国家与地区的法律法规，合理合规使用网络工具。
