# ElevenBox v0.5.0 前后端接口与事件契约（`docs/api.md`）

- **版本**：`v0.5.5`（在 `v0.5.4` 基础上追加订阅节点覆写编辑兼容扩展）
- **状态**：已与老码对齐定稿，作为编码与验收唯一契约（后续任何变更须留痕并双方确认）
- **兼容性原则**：所有新增字段均为可选或带安全默认值；不删除、不破坏 v0.4.9 已有 Wails 方法签名；旧版 `state.json` 必须无损迁移读取；**新增 UI/前端设置字段严禁透传至严格解码的 Helper 请求**（`internal/helper/server.go:222`，`StartRequest.UnmarshalJSON` 见 `internal/helper/protocol.go:186`）。

### 变更记录（v0.5.16）

- 实时诊断的活跃连接按连接 ID 更新。已有连接保留相对顺序，新连接追加到末尾。悬停或手动暂停时，表格和连接计数使用同一份快照。读取异常时保留上次快照并提示重试，收到有效的空列表或断开后清除旧连接。运行日志读取失败单独提示。

- macOS 在切换到 TUN 之前检查两个公网 IPv4 目标的路由。遇到其他 VPN 接管时保留当前连接并返回冲突提示。启动后等待两条路由都指向同一张符合 ElevenBox 地址规则的 utun 网卡，再报告 `tunActive`。如果路由未就绪，最多重建一次。
- macOS 的 TUN 连通性测试通过系统 IPv4 路由发出，不指定本地 HTTP 代理。后台每 45 秒核对原网卡、索引和地址。路由失效时设置 `tunActive=false`、`healthStatus=degraded` 和 `tunError`。开启自动故障转移且无其他 VPN 冲突时，尝试用当前节点重新连接。Helper 协议仍为 v8。
- 分组、节点删除及后台服务操作使用应用内确认框。分组确认展示组名和节点数。确认后重新读取连接状态，拒绝删除正在使用的节点及其分组。

### 变更记录（v0.5.15 · 2026-12-29）
- `AppSettings` 新增可选字段 `ipv6Mode`（`omitempty`），取值 `block` / `proxy` / `off`。缺省或旧配置没有 `ipv6Mode` 时必须视为 `block`。旧字段 `proxyIPv6` 仅保留反序列化兼容，不得再把 `proxyIPv6=true` 当成默认双栈代理。
- `block`（防泄漏 · 仅走 IPv4（推荐））：`tun-in` 保持双栈 IPv4 + IPv6 ULA，`auto_route: true`，`route_exclude_address` 保留原 IPv4 排除段以及 `fe80::/10`、`ff00::/8`。`dns-remote`、全部 `dns-scene-*`、`dns-direct` 使用 `strategy: ipv4_only`。`dns.servers` 增加 `{"tag":"dns-empty","address":"rcode://success"}`，经 TUN 的 AAAA 查询指向 `dns-empty` 且 `disable_cache: true`。国内直连 A 查询仍走 `dns-direct`。`route.rules` 在 `bypassLan` 与 direct 规则之后，对剩余 IPv6 目标使用 `action: reject`。生成配置不得再出现 sing-box 1.12+ 的 `action: predefined`。
- `proxy`（双栈代理（支持纯 IPv6 节点））：`tun-in` 双栈接管 IPv6 ULA；DNS 保持 `prefer_ipv4`，不强杀 AAAA；首位路由仍是 `sniff`。
- `off`（关闭接管（纯 IPv4 兼容））：`tun-in.address` 仅保留 IPv4 `172.23.<octet>.1/30`，不含 IPv6 ULA。
- `block` 与 `proxy` 模式下，宿主禁用 IPv6 导致双栈 TUN 启动失败时，本地启动与 Helper 启动仍走 `RetryTUNStart`，降级纯 IPv4 重试一次。默认 TUN stack 仍为 `gvisor`。
- 设置页将「代理 IPv6 流量」开关改为「IPv6 处理模式」下拉。已连接时切换该模式按现有设置变更路径重连生效。
- Helper `ProtocolVersion` 从 7 升到 8。`legacySettings` 必须能解析 `ipv6Mode` 与旧 `proxyIPv6`。`DisallowUnknownFields` 保持不变，未知字段仍拒绝。
- macOS 停止 sing-box / elevenbox-tun 时先 `SIGTERM`，最多等待 2.5 秒，超时再 `SIGKILL`。Windows 停止路径保持原样。急救 `CleanupOrphans` 在 Helper socket 可连且鉴权通过时，即使 `ProtocolVersion` 不匹配也要调用 `/v1/stop`。`cleanupStaleOwnCore` 同时识别残留的 `elevenbox-tun run -c stdin`。
- macOS 网络急救检查活跃网络服务 DNS，若包含 ElevenBox TUN 私有段 `172.23.*` 或 `fdfe:dcba:9876:*`，则 `networksetup -setdnsservers <svc> Empty`。Helper 以 root 可用时再执行 `dscacheutil -flushcache` 与 `killall -HUP mDNSResponder`，参数直传，不拼接 shell。

### 变更记录（v0.5.14 · 2026-12-29）
- `AppSettings` 新增可选字段 `proxyIPv6`。缺省或 `state.json` 无该字段时必须视为 `true`（开启），不得落成 Go 零值 `false`。设置页提供「代理 IPv6 流量」开关，默认开启。
- 开启时：`dns-remote`、全部 `dns-scene-*` 与 `dns-direct` 保持 `prefer_ipv4`，不强杀 AAAA；依赖首位 `action: "sniff"` 透传域名，兼容纯 IPv4、纯 IPv6 与双栈节点。
- 关闭时：`dns-remote` 与全部 `dns-scene-*` 显式 `"strategy": "ipv4_only"`；对代理与专属线路域名的显式 `query_type: ["AAAA"]` 返回 `action: "predefined"`、`rcode: "NOERROR"` 空应答。`dns-direct` 仍保持 `prefer_ipv4`，国内直连不受影响。
- 无论该开关开或关，TUN 入站 `tun-in` 都必须双栈接管 IPv6：`address` 同时包含原 IPv4 `/30` 与私有 ULA `/126`（形如 `fdfe:dcba:9876:<hex>::1/126`），`auto_route: true`，`route_exclude_address` 保留 `10.0.0.0/8`、`192.168.0.0/16`、`169.254.0.0/16` 并补充 `fe80::/10`、`ff00::/8`。关闭开关不得撤掉 TUN IPv6 接管。
- 仅当宿主禁用 IPv6 导致双栈 TUN 初始化或路由失败时，本地启动与 Helper 启动两条路径才自动降级为仅 IPv4 `address` 重试一次，并写诊断日志。默认 TUN stack 仍为 `gvisor`。
- Helper `ProtocolVersion` 从 6 升到 7。旧 Helper 判定不兼容并走现有重装路径。`proxyIPv6` 属于 Helper 编译所需运行设置，经 `legacySettings` 进入严格解码的 `StartRequest`；缺省仍按 `true` 处理。`DisallowUnknownFields` 与全部安全校验保持不变。严格解码仍在 `internal/helper/server.go:222` 与 `internal/helper/protocol.go` 的 `StartRequest.UnmarshalJSON`。
- 实时诊断默认主节点出站链文案统一为「默认节点 → <节点名>」，与专属线路「ChatGPT / OpenAI 专线 → <节点名>」同一箭头方向。不改 `NodeOutboundTag`。

### 变更记录（v0.5.13 · 2026-12-29）
- 后端仍是预设唯一数据源，`GetBuiltinServicePresets()` 现返回 11 组：chatgpt / claude / gemini / grok / google / cursor / youtube / netflix / telegram / x / github。快捷添加带与「查看内置名单」双 Tab 弹窗全部同步这 11 组。
- 新增 `grok` · Grok / xAI，徽标 GK，域名 `grok.com`、`x.ai`。与 `x` · X / Twitter 相互独立，互不抢流。
- 新增 `google` · Google，徽标 GG，域名 `google.com`、`googleapis.com`、`gstatic.com`、`googleusercontent.com`、`g.co`、`goo.gl`、`google.com.hk`。
- 编译与 `TestDomainRoute` 匹配时，更具体的 gemini（`gemini.google.com` / `aistudio.google.com` / `generativelanguage.googleapis.com` / `notebooklm.google.com`）与 youtube（`youtube.com` / `googlevideo.com` 等）始终排在宽泛的 google 之前。无论用户添加顺序如何，规则都按「具体服务优先于 google」生成。同时开启 Gemini 到节点 A、Google 到节点 B 时，`gemini.google.com` 不得被 `google.com` / `googleapis.com` 抢走。
- chatgpt 预设去掉已被 `openai.com` 覆盖的 `auth0.openai.com`，补齐 `oai.com`、`sora.com`、`chatgpt.livekit.cloud`、`turn.livekit.cloud`、`featuregates.org`、`statsigapi.net`。最终共 10 个域名，无前导点、全小写。
- 实时诊断把出站链译成可读名称：`scene-chatgpt` 显示为「ChatGPT / OpenAI 专线」，其他 `scene-<serviceId>` 显示为预设服务名加「专线」；`node-<id>` 匹配 `state.Nodes` 显示真实节点名，并兼容 `node-node-...` 的单层去前缀。`proxy` 显示为默认节点，`direct` 显示为直连，`block` 显示为拦截。不改 `NodeOutboundTag` 规则。列表与详情抽屉都不得再出现裸 `node-node-`。
- `compileServiceRouteSelectors` 生成的 `scene-*` selector 将 `interrupt_exist_connections` 设为 true；主 `proxy` selector 仍为 false。切换 ChatGPT 节点只断开 ChatGPT 自己的旧长连接。`SetServiceRouteNode` 在 `SwitchProxy` 失败并回退 `Connect()` 时补打错误日志。
- 每条已启用且绑定有效节点的专属线路编译独立远程 DNS：tag `dns-scene-<serviceId>`，address `https://1.1.1.1/dns-query`，detour `scene-<serviceId>`。对应服务域名指向该 DNS。`dns-remote` 继续供其他代理流量使用。
- 规则优先级保持：自定义 direct/block 高于专属线路，专属线路高于自定义 proxy。仅直连模式暂停专属线路。未绑定或节点失效时回退默认主节点。
- Helper `ProtocolVersion` 从 5 升到 6。旧 Helper 判定不兼容并走现有重装路径。`DisallowUnknownFields` 与全部安全校验保持不变。严格解码仍在 `internal/helper/server.go:222` 与 `internal/helper/protocol.go:186`。

### 变更记录（v0.5.12 · 2026-12-29）
- 新增「应用 / 服务专属线路」：`model.RoutingConfig` 增加可选字段 `serviceRoutes`（`omitempty`；未配置时 JSON 不带该字段）。`ServiceRouteRule` 字段为 `serviceId`、`nodeId`（空串表示跟随默认主节点）、`nodeName`（omitempty）、`subscriptionId`（omitempty）、`enabled`（缺省 true）。不改 `model.RoutingRule`。`serviceRoutes` 只存在 `state.json` 的 `Routing` 中，不进 `traffic.json`。读取时补默认值；`GetState` 深拷贝新切片；备份校验把缺省空值视为合法。
- 后端是 9 组预设的唯一数据源。新增只读方法 `GetBuiltinServicePresets()`，返回 chatgpt / claude / gemini / cursor / youtube / netflix / telegram / x / github 及其域名。国内 AI（DeepSeek / Kimi / 豆包等）继续留在现有国内直连名单。
- 每条启用且绑定了明确节点的专属线路编译轻量 selector，tag 为 `scene-<serviceId>`，复用已编译的 `node-<id>` 池，default 指向绑定节点；节点失效时编译与运行都回退 `"proxy"`，不得报错断网。
- 规则优先级：sniff → hijack-dns → TUN 防回环 → 节点服务器直连 → bypassLan → clash_mode direct → CustomRules 的 direct / block → 已启用 ServiceRoutes → CustomRules 的 proxy → clash_mode global → 广告拦截 → 国内直连 → clash_mode rule。强制直连和屏蔽拦截仍高于专属线路；已启用且绑定有效节点的专属线路命中后走 `scene-<serviceId>`，因此出厂默认和用户自加的强制代理（如 `openai.com`、`github.com`）不能再把已绑定节点的专属线路截去默认主节点。未绑定节点或节点已失效的专属线路按现有回退语义走默认主节点，不得断网。仅直连时暂停专属线路。对应 DNS 规则同样是：自定义直连 → 专属线路远端 DNS → 自定义代理。已启用专属线路的域名同步走远端 DNS。
- 新增 `SetServiceRouteNode(serviceID, nodeID)`：若运行内核已有 `scene-<serviceId>`，走 `runner.SwitchProxy("scene-"+serviceID, targetTag)` 零断流热切；仅当该出站组尚未编译时才平滑重连。添加或移除专属线路走现有 `UpdateRouting` 并平滑生效。
- 订阅刷新时，若原 `nodeId` 失效，优先在同一 `subscriptionId` 下按 `nodeName` 续绑新 `nodeId`。仍找不到或节点被删除时回退默认主节点。前端在该行下方显示「原绑定节点「xxx」已下线，已自动回退至默认节点」。
- `TestDomainRoute` 识别专属线路，返回命中的服务名和实际目标节点名（`serviceId` / `serviceName` / `nodeName`）。命中专属线路时 `reason` 收成一行，例如：`专属线路 openai.com · 命中「ChatGPT / OpenAI」→ 出口：美国硅谷 AI 专线 04`，前端不再把服务名和节点名重复展示。
- Helper `ProtocolVersion` 从 4 升到 5。旧 Helper 判定不兼容并走现有重装路径。`StartRequest` 继续携带 `RoutingConfig`；Helper 自己编译配置，因此必须认识 `serviceRoutes`。严格解码仍在 `internal/helper/server.go:222` 与 `internal/helper/protocol.go:186`。未配置时 `serviceRoutes` 因 `omitempty` 不出现在 JSON 中。

```ts
export interface ServiceRouteRule {
  serviceId: string
  nodeId: string            // 空串表示跟随默认主节点
  nodeName?: string
  subscriptionId?: string
  enabled: boolean          // 缺省 true
}

export interface ServicePreset {
  id: string
  name: string
  badge: string
  domains: string[]
}

GetBuiltinServicePresets(): Promise<ServicePreset[]>
SetServiceRouteNode(serviceID: string, nodeID: string): Promise<void>
```

### 变更记录（v0.5.5 · 2026-12-24）
- 支持编辑所有节点（含订阅分组与手动导入节点）的优选域名/服务器地址、端口、名称、TLS SNI、传输 Host，采用 `AppState.nodeOverrides` 独立覆写层 + 有效节点投影向后兼容架构，不修改 `model.Node` 核心持久结构，不触碰 Helper 严格解码边界：
  - `GetState()` 签名不变，返回投影后的有效 `nodes` 及 `nodeOverrides`（并提供原订阅值对照供编辑弹窗展示）；
  - 新增 `UpdateNodeOverride(nodeId, patch)` 与 `ResetNodeOverride(nodeId)`，支持字段级清除回退原值、整节点一键恢复原值，以及编辑当前激活节点连接字段时自动重编译热重连；
  - `RefreshSubscription` 按 `(subscriptionId, baseNodeId)` 重放覆写并保留未匹配孤儿覆写，返回值带出未匹配计数提示；`DeleteNode` / `DeleteSubscription` 同步清理对应覆写；本地备份保持 `SchemaVersion = 1` 与 `omitempty` 向后兼容。

### 变更记录（v0.5.4 · 2026-12-24）
- `AppSettings.accentColor` 枚举收敛为 3 套高定主题色：`'swiss' | 'glacier' | 'emerald'`（展示名依次为「瑞士墨白」「冰川极光」「松雾青瓷」），默认值调整为 `'swiss'`；
- 向后兼容读取规则：历史配置中旧值 `'sky'` / `'indigo'` 安全映射为 `'glacier'`，`'amber'` / `'rose'` 或未知值安全回退为 `'swiss'`，保留既有 `'emerald'` 键值无损兼容；严禁透传进 Helper。

### 变更记录（v0.5.3 · 2026-12-22）
- 首页流量统计支持「仅代理 / 全部」范围切换，向后兼容扩展流量查询契约（既有方法签名与全量返回字段不变，不改 Helper）：
  - `GetTrafficHistory` 的 `DailyTrafficRecord` 和 `GroupTrafficBucket` 均新增可选字段 `proxy?: { upload: number; download: number }` 与 `detailBytes?: number`（`detailBytes` 为明细覆盖的上下行字节总和，缺省视为无覆盖，缺 `proxy` 不推算）。
  - `GetTrafficBreakdown` 的 `TrafficBreakdown` 新增可选字段 `proxyTopApps?: TrafficRankItem[]`、`proxyTopDomains?: TrafficRankItem[]`、`proxyRanksIncomplete?: boolean`；`topNodes` 不变。新后端无记录返回空数组并明确返回布尔值（`true` 表示所选范围含缺失历史）；旧端缺榜视为不可用，严禁回退全量榜。
  - 细粒度按日存储上限升级为全量与代理各自按日每维独立保留 Top 50（尾项归 `__other__`），避免大流量直连挤掉代理榜首。

### 变更记录（r3 · 2026-12-21）
- 确认 Milestone 1 契约解释：统一以 §3.2 正文 `GetPendingDeepLink()` 非破坏性读取摘要、仅在 `ConfirmPendingDeepLink` / `DismissPendingDeepLink` 时一次性消费（修正 r2 摘要行笔误）；正式补充 `SpeedTestState` 六字段定义（`taskId`, `kind`, `completed`, `total`, `running`, `cancelled`）。

### 变更记录（r2 · 2026-12-21）
- 确立共享单次遥测采样快照机制，旧 `GetConnections()` 仅读缓存，避免多方消费同一增量；失败连接与 DNS 标注来源与覆盖受限。
- `ExitInfo` 增加 `viaProxy`、`provider` 标识，明确强制仅经当前激活代理端口探测、禁止静默直连回退，设置新增 `autoProbeExitInfo`（默认 `true`）。
- 流式测速事件改为最小脱敏字段，严禁推送完整 `NodeItem`；新增测速快照回读方法 `GetSpeedTestState()`。
- 协议导入改为后端一次性 `pendingId` 队列 + 脱敏摘要接口 `GetPendingDeepLink()` / `ConfirmPendingDeepLink(pendingId, name)` / `DismissPendingDeepLink(pendingId)`，原链接不直接暴露给事件总线。
- `TrafficBreakdown` 新增 `unattributedUpload`、`unattributedDownload`、`isApproximate: true` 与 `otherBytes`。
- 明确本地备份恢复走独立事务，导出与恢复分开验收。

---

## 1. 运行状态与出口探测（对应 M2）

### 1.1 `RuntimeStatus`（扩展现有 `GetRuntimeStatus()` 返回结构）

在 v0.4.9 现有字段基础上，**正式约定由后端填充以下字段**：

```ts
export interface ConfigWarning {
  code: string        // 如 'TUN_AUTH_FAILED' | 'SYSPROXY_FAILED' | 'CORE_MISSING' | 'PORT_CONFLICT'
  level: 'warn' | 'error'
  title: string       // 面向用户的简短中文标题
  detail: string      // 具体原因（已脱敏，不含敏感凭据）
  action?: 'retry_takeover' | 'relaunch_admin' | 'emergency_recover' | 'open_logs' | 'switch_system_proxy'
}

export interface RuntimeStatus {
  // ...保留 v0.4.9 全部已有字段...
  activeMixedPort?: number      // 当前实际生效的混合代理端口（从启动成功会话读取，停止清空，未知省略）
  activeCorePath?: string       // 当前实际运行的内核路径（从启动成功会话读取，Helper 路径无法确认时省略，勿用本地配置代填）
  viaHelper?: boolean           // TUN 是否通过 Helper 服务运行
  telemetryError?: string       // 遥测读取异常时的脱敏错误原因（正常为空；采样失败保留上次成功时间）
  telemetryLastOkAt?: string    // 最近一次遥测采样成功的 RFC3339 时间
  systemProxyError?: string     // 最近一次设置/恢复系统代理失败原因（恢复成功时清除）
  tunError?: string             // 最近一次启动或授权 TUN 失败原因（恢复成功时清除）
  configWarnings?: ConfigWarning[] // 按来源记录的当前告警列表（恢复时按来源清除）
}
```

### 1.2 `GetExitInfo(forceRefresh: boolean): Promise<ExitInfo>`（新增）

探测当前激活代理出口的公网 IP 与地理归属。

- **行为约束**：
  - 未连接或设置关闭自动探测（非手动触发）时返回 `{ status: 'idle' }`，不发起外网请求。
  - **强制仅经当前激活本地代理端口（`activeMixedPort`）探测，严禁静默直连回退**（超时 ≤ 5s）；采用免 Key HTTPS 公开地理接口（主备 2 源，不附带任何用户标识）。
  - 后端对同一活跃节点缓存结果（建议 5 分钟），切换节点或断开时立即丢弃旧结果；仅 `forceRefresh = true` 或缓存失效时重测。
  - 探测失败时返回 `status: 'error'` 与脱敏 `error` 文案，**不抛出未捕获异常阻塞首页**。

```ts
export interface ExitInfo {
  status: 'idle' | 'ok' | 'error'
  viaProxy: boolean      // 实际是否经当前激活代理端口探测（ok 时必须为 true）
  provider?: string      // 本次命中的探测源标识（仅用于诊断）
  ip?: string
  countryCode?: string   // ISO 3166-1 alpha-2，如 'HK' | 'JP' | 'SG' | 'US'
  countryName?: string   // 如 '中国香港' | '日本'
  region?: string        // 城市/地区（可选）
  isp?: string           // 运营商/ASN（可选）
  latencyMs?: number     // 探测耗时
  checkedAt?: string     // RFC3339 时间
  nodeId?: string        // 探测时对应的活跃节点 ID
  error?: string         // status === 'error' 时的可读原因
}
```

---

## 2. 实时诊断增强（对应 M1）

### 2.1 共享采样快照与 `ConnectionInfo`

- 后端改为**单次统一采样快照**（修复多方调用消费同一流量增量问题），旧接口 `GetConnections()` 仅读取最近缓存快照；采样不可用时由遥测状态暴露 `telemetryError` 并保留上次成功时间 `telemetryLastOkAt`，不与真实空列表混淆。
- 失败连接与 DNS 查询**仅从内核脱敏日志解析**，不将快照中消失的连接判为失败；结果附带来源与采集受限标记。

```ts
export interface ConnectionInfo {
  // ...保留 v0.4.9 已有字段: id, host, destination, network, rule, chain, upload, download, start...
  status?: 'active' | 'failed'   // 默认 'active'
  source?: 'snapshot' | 'log'    // 区分活跃快照与日志解析
  failReason?: string            // status === 'failed' 时的脱敏可读原因
  processName?: string           // 发起进程名，缺失时前端展示“未知”
  processPath?: string           // 可选进程路径（展示前脱敏裁剪）
  appIcon?: string               // 可选 data:image/png;base64,...（Windows 纯 Go 进程路径 LRU 缓存≤64；失败或他端省略回退默认图标）
  rulePayload?: string           // 命中的具体规则内容
}
```

### 2.2 新增诊断辅助方法

| 方法签名 | 说明 | 错误处理 |
| --- | --- | --- |
| `GetFailedConnections(): Promise<DiagnosticListResult<ConnectionInfo>>` | 返回日志解析的近期失败连接（最多 200 条，倒序），含 `limitedCoverage: true` 与采集可用态 | 采集异常显式返回错误，不伪装为空 |
| `ClearFailedConnections(): Promise<void>` | 清空内存中的失败连接缓冲 | 失败返回 error |
| `GetDnsRecords(): Promise<DiagnosticListResult<DnsRecord>>` | 返回日志解析的近期 DNS 查询记录（最多 200 条，倒序），含 `limitedCoverage: true` 与采集可用态 | 采集异常显式返回错误，不伪装为空 |
| `ClearDnsRecords(): Promise<void>` | 清空内存中的 DNS 查询记录 | 失败返回 error |

```ts
export interface DiagnosticListResult<T> {
  items: T[]
  available: boolean         // 采集来源是否可用（与 items.length === 0 明确区分）
  limitedCoverage: boolean   // true：基于日志/快照，可能不含未记录的瞬时事件
  source: 'log' | 'snapshot'
  lastUpdatedAt?: string
  error?: string
}

export interface DnsRecord {
  id: string
  time: string          // RFC3339
  domain: string
  qtype: string         // 'A' | 'AAAA' | 'HTTPS' | 'SRV' 等
  answers: string[]     // 解析结果列表
  status: 'ok' | 'error'
  source: 'log'
  error?: string
  latencyMs?: number
  server?: string       // 使用的 DNS 上游标识（已脱敏）
}
```

---

## 3. 流式测速与协议一键导入（对应 M3）

### 3.1 流式测速事件与取消接口

原有 `TestLatencyAll`、`TestLatencyGroup`、`TestAllNodes`、`TestSpeedGroup` 签名保持不变（最终仍返回 `NodeItem[]`），执行期间通过 Wails `EventsEmit` 推送进度：

- **事件名**：`speedtest:progress`（**严禁推送完整 `NodeItem`，仅传最小指标与脱敏错误**）
  ```ts
  export interface SpeedTestProgressEvent {
    taskId: string
    kind: 'latency' | 'speed'
    nodeId: string
    latencyMs?: number
    speedBps?: number
    error?: string         // 已脱敏简短错误
    completed: number
    total: number
  }
  ```
- **事件名**：`speedtest:done`（每个 `taskId` 终态仅发一次，取消传播到实际请求且任务彻底退出后再释放互斥）
  ```ts
  export interface SpeedTestDoneEvent {
    taskId: string
    kind: 'latency' | 'speed'
    completed: number
    total: number
    cancelled: boolean
  }
  ```
- **新增方法**：
  - `CancelSpeedTest(): Promise<void>`：取消当前进行中的批量测速任务；取消信号传播至底层请求，任务退出后才解除并发互斥。
  - `GetSpeedTestState(): Promise<SpeedTestState>`：供前端切换/重开节点页时回读当前运行中的测速任务进度。
  - 若已有批量测速任务正在运行，再次调用批量测速方法返回明确错误提示（`ERR_SPEEDTEST_BUSY`）。

```ts
export interface SpeedTestState {
  taskId: string
  kind: 'latency' | 'speed' | ''
  completed: number
  total: number
  running: boolean
  cancelled: boolean
}
```

### 3.2 URL Scheme 一键导入（一次性待确认队列）

- **支持协议**：
  - P0 默认支持：`elevenbox://install-config?url=<encoded>[&name=<encoded>]`（Windows 当前用户注册，macOS 包声明 + 原生 URL 回调）。
  - 第三方协议（`clash://`、`clashmeta://`）：不主动抢占，在设置页提供用户主动开关或系统默认应用引导。
- **安全机制**：冷启动与热唤起统一入后端内存待确认队列并分配一次性 `pendingId`；**原始订阅链接仅后端短暂留存（过期自动清理），事件与摘要仅传脱敏信息**。
- **Wails 事件**：`deeplink:pending`（Payload 仅含 `{ pendingId }`，前端收到后拉取脱敏摘要）。
- **新增方法**：
  - `GetPendingDeepLink(): Promise<PendingDeepLinkSummary | null>`：拉取队首待确认导入摘要（冷启动挂载完成后调用一次，或响应 `deeplink:pending` 事件）。
  - `ConfirmPendingDeepLink(pendingId: string, groupName: string): Promise<number>`：后端取出原链接执行导入校验（含重复链接检查），完成后销毁一次性条目。
  - `DismissPendingDeepLink(pendingId: string): Promise<void>`：用户取消时立即销毁待确认条目。
  - `GetSchemeAssociationStatus(): Promise<{ elevenboxRegistered: boolean; clashRegistered: boolean; supported: boolean; needsSystemSettings?: boolean; detail?: string }>`
  - `SetClashSchemeAssociation(enabled: boolean): Promise<void>`

```ts
export interface PendingDeepLinkSummary {
  pendingId: string
  scheme: 'elevenbox' | 'clash' | 'clashmeta'
  maskedUrl: string      // 已脱敏的订阅链接展示（隐藏 token/key/password 查询参数）
  host: string           // 订阅域名，便于用户识别来源
  suggestedName?: string
  receivedAt: string
}
```

---

## 4. 流量去向排行（对应 M4）

### 4.1 `GetTrafficBreakdown(rangeKey: TrafficRangeKey, groupId?: string): Promise<TrafficBreakdown>`（新增）

- `rangeKey`: `'7d' | 'this_month' | 'last_month' | 'this_quarter' | 'last_quarter' | 'this_year'`
- `groupId`: 可选订阅分组 ID；省略或 `'all'` 表示全部。

```ts
export interface TrafficRankItem {
  key: string            // 应用名 / 域名 / 节点 ID
  label: string          // 展示名称
  upload: number         // 字节
  download: number       // 字节
  total: number          // upload + download
  appIcon?: string       // 仅按应用排行可选
}

export interface TrafficBreakdown {
  rangeKey: string
  groupId: string
  hasBreakdown: boolean          // 所选周期是否存在细粒度记录（旧历史数据为 false）
  isApproximate: boolean         // true：基于活跃采样与每日 Top 50 截断汇总的近似排行
  proxyUpload: number
  proxyDownload: number
  directUpload: number
  directDownload: number
  unattributedUpload: number     // 未归属流量（有值时前端展示）
  unattributedDownload: number
  topApps: TrafficRankItem[]     // 最多 10 条（含 __other__ 其他项）
  topDomains: TrafficRankItem[]  // 最多 10 条（含 __other__ 其他项）
  topNodes: TrafficRankItem[]    // 最多 10 条（含 __other__ 其他项；不变，天然仅统计代理节点）
  proxyTopApps?: TrafficRankItem[]    // v0.5.3 仅代理按应用最多 10 条（含 __other__；新后端无记录返回 []）
  proxyTopDomains?: TrafficRankItem[] // v0.5.3 仅代理按域名最多 10 条（含 __other__；新后端无记录返回 []）
  proxyRanksIncomplete?: boolean      // v0.5.3 新后端明确返回布尔值；true 表示所选范围含缺失代理榜明细的历史记录
}
```

- **存储上限与兼容契约**：
  - 后端按日持久化细粒度桶时，**全量与代理各自按日每维（应用/域名）独立最多保留 Top 50**（节点维度 Top 50），剩余流量归入保留键 `__other__`，防止大流量直连挤掉代理榜首并控制本地状态文件体积。
  - 新后端在无记录时 `proxyTopApps` / `proxyTopDomains` 返回空数组 `[]` 并明确返回 `proxyRanksIncomplete` 布尔值；`proxyRanksIncomplete === true` 表示所选周期包含缺失代理榜明细的历史天。
  - 旧端缺失代理榜字段时视为不可用，**严禁回退展示全量榜**。

### 4.2 `GetTrafficHistory`（v0.5.3 向后兼容扩展）

保持既有方法签名与全部全量汇总字段不变，在逐日记录与分组汇总结构中向后兼容新增可选字段：

```ts
export interface ProxyTrafficBytes {
  upload: number
  download: number
}

// DailyTrafficRecord 与 GroupTrafficBucket 均向后兼容新增以下可选字段：
export interface TrafficProxyExtension {
  proxy?: ProxyTrafficBytes  // 仅代理上下行字节摘要；缺省不推算
  detailBytes?: number       // 明细覆盖的上下行字节总和；缺省视为无覆盖
}
```

---

## 5. 桌面常驻细节、快捷键、备份恢复与外观设置（对应 M5 & M7）

### 5.1 `AppSettings`（向后兼容新增可选字段）

```ts
export type AccentColor = 'swiss' | 'glacier' | 'emerald'
// 展示名：'swiss' = 瑞士墨白（默认）、'glacier' = 冰川极光、'emerald' = 松雾青瓷（沿用原淡雅鼠尾草色值）
// 旧配置向后兼容映射：'sky' | 'indigo' -> 'glacier'；'amber' | 'rose' 或未知值 -> 'swiss'；'emerald' 保持不变
export type ReducedMotionMode = 'system' | 'on' | 'off'

export interface HotkeySettings {
  toggleConnect?: string      // 规范格式如 'Ctrl+Alt+E' 或 'Cmd+Shift+E'，空串表示未启用
  cycleRoutingMode?: string
}

export interface AppSettings {
  // ...保留 v0.4.9 全部已有字段...
  autoProbeExitInfo?: boolean         // 默认 true：仅已连接时自动经当前代理探测出口 IP
  accentColor?: AccentColor           // 默认 'swiss'（瑞士墨白）
  reducedMotion?: ReducedMotionMode   // 默认 'system'
  associateClashScheme?: boolean      // 默认 false
  hotkeys?: HotkeySettings
}
// 契约红线：上述 UI/桌面偏好字段严禁透传进 Helper 严格解码请求（internal/helper/server.go:222）。
```

### 5.2 窗口可见性与系统电源事件

- **Wails 事件**：`system:power`
  - Payload：`{ state: 'locked' | 'unlocked' | 'suspended' | 'resumed' }`
  - 前端结合 `document.visibilityState` 与 `system:power` 统一开关高频轮询。
- **新增方法**：`SetWindowForegroundState(visible: boolean): Promise<void>`（可选，供后端同步降低后台非必要轮询/事件推送）。

### 5.3 全局快捷键接口

| 方法签名 | 说明 |
| --- | --- |
| `GetHotkeyStatus(): Promise<HotkeyStatusResult>` | 返回各动作当前已注册状态与冲突错误 |
| `UpdateHotkeys(hotkeys: HotkeySettings): Promise<HotkeyStatusResult>` | 尝试注册新快捷键；某项被占用时该项返回 `error` 并保持未生效，不影响其他项 |

```ts
export interface HotkeyActionStatus {
  accelerator: string
  registered: boolean
  error?: string
}

export interface HotkeyStatusResult {
  supported: boolean
  toggleConnect: HotkeyActionStatus
  cycleRoutingMode: HotkeyActionStatus
}
```

- **快捷键触发事件**（供前端同步 UI 状态与 Toast）：`hotkey:triggered`，Payload：`{ action: 'toggleConnect' | 'cycleRoutingMode', result?: string, error?: string }`。

### 5.4 本地备份与恢复接口

| 方法签名 | 说明 |
| --- | --- |
| `ExportBackup(options: BackupExportOptions): Promise<BackupOperationResult>` | 弹出系统保存对话框并写入 `.elevenbox-backup.json`；用户取消时 `cancelled: true` |
| `PickAndPreviewBackup(): Promise<BackupPreviewResult>` | 弹出系统文件选择框，校验 JSON 结构与版本兼容性，返回摘要供二次确认弹窗展示 |
| `RestoreBackup(filePath: string, mode: 'full' | 'rules_only'): Promise<BackupOperationResult>` | 执行恢复前自动写入 `state.json.pre-restore.bak`，原子覆盖并重载配置；失败时回滚原文件 |

```ts
export interface BackupExportOptions {
  mode: 'full' | 'sanitized_template'
  includeTrafficHistory: boolean
}

export interface BackupPreviewResult {
  cancelled?: boolean
  valid: boolean
  filePath?: string
  schemaVersion?: number
  appVersion?: string
  exportedAt?: string
  mode?: 'full' | 'sanitized_template'
  subscriptionCount: number
  nodeCount: number
  customRuleCount: number
  trafficDayCount: number
  error?: string
}

export interface BackupOperationResult {
  cancelled?: boolean
  success: boolean
  filePath?: string
  rollbackBackupPath?: string
  requiresReconnect?: boolean
  message: string
}
```

### 5.5 节点覆写编辑（v0.5.5 向后兼容扩展）

面向所有节点（含订阅分组节点与手动导入节点）支持修改优选域名/服务器地址、端口、名称、TLS SNI 与传输 Host，不暴露密码/UUID/私钥等敏感凭据。

- **持久化与投影契约**：
  - `AppState` 顶层新增可选字段 `nodeOverrides?: Record<string, Record<string, NodeOverride>>`（键为 `[subscriptionId][baseNodeId]`，`omitempty`）；
  - `AppState.Nodes` 始终保留订阅/导入原值，严禁测速或自动优选写回逻辑将投影覆写值反向污染原值；
  - 在 `GetState()`、sing-box 编译（含 `buildProxyOutbound` 与 TUN 旁路 `collectNodeEndpoints`）、单测/批量测速及导出时统一投影为有效节点（不改 `Node.ID`）。
  - **Helper 红线**：`nodeOverrides` 仅存 `AppState` 并在编译/投影前合入既有节点字段，严禁透传至 `internal/helper/server.go` 严格解码请求。

| 方法签名 | 说明 |
| --- | --- |
| `UpdateNodeOverride(nodeId: string, patch: NodeOverridePatch): Promise<NodeOverrideResult>` | 字段级覆写或回退单个字段（`undefined`=不改，`null`=恢复订阅原值，非空值=覆写）；校验 `server` 非空且 `port` 在 `1..65535`；若所有字段覆写均清空则自动删除空 override 条目 |
| `ResetNodeOverride(nodeId: string): Promise<NodeOverrideResult>` | 一键清除指定节点全部覆写并恢复订阅原值 |

```ts
export interface NodeOverride {
  name?: string
  server?: string    // 优选域名或 IP
  port?: number      // 1..65535
  sni?: string       // TLS 伪装域名
  host?: string      // 传输层 Host（ws / http / httpupgrade / grpc）
}

export interface NodeOverridePatch {
  name?: string | null
  server?: string | null
  port?: number | null
  sni?: string | null
  host?: string | null
}

export interface NodeOverrideResult {
  ok: boolean
  reconnected: boolean   // 命中当前激活节点且修改连接字段（server/port/sni/host）并触发重连时为 true；仅改 name 免重连
  node?: NodeItem        // 投影后的最新有效节点
  hasOverride?: boolean
  error?: string
}
```

- **订阅更新、删除与备份兼容**：
  - `GetState()` 同步返回投影后的有效 `nodes`、`nodeOverrides` 与不落盘的 `baseValues`（原订阅值摘要，供前端编辑弹窗展示对照）；
  - 为保持既有 `RefreshSubscription(subId)` 返回节点数 `int` 的向后兼容签名，新增 `RefreshSubscriptionDetailed(subId)` 与 `RefreshAllSubscriptionsDetailed()`，刷新后按 `(subscriptionId, baseNodeId)` 自动重放 `nodeOverrides` 保留用户修改；因节点 ID 漂移未匹配的覆写作为孤儿保留并在返回结果带出 `unmatchedOverrideCount` 提示前端，不做名称模糊匹配；
  - `DeleteNode` 与 `DeleteSubscription` 同步清理对应 `nodeOverrides`；
  - 本地备份维持 `SchemaVersion = 1` 且 `nodeOverrides` 仅非空时序列化（`omitempty`），旧备份无此字段时平滑按空 map 恢复。

---

## 6. 通用错误码与安全红线

1. **脱敏红线**：`RuntimeStatus` 告警、`ConnectionInfo`、`DnsRecord`、`BackupOperationResult` 与 `sanitized_template` 导出结果中，**严禁泄露**订阅 URL 参数令牌、节点 `password`/`uuid`/`private_key` 或自定义敏感请求头。
2. **错误透传**：所有可能失败的异步方法必须返回明确的中文可读错误信息，前端不得把接口异常静默当作“空数据”或“操作成功”。
3. **版本落盘**：定稿后由老码在 v0.5.0 分支同步维护仓库内的 `docs/prd.md` 与 `docs/api.md`，任何契约变更须先回传阿策确认并记录变更原因。
