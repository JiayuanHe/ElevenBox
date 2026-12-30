import { safePreview } from './safety'
import type {
  BackupExportOptions, BackupOperationResult, BackupPreviewResult, HotkeySettings, HotkeyStatusResult, TrafficBreakdown, SpeedTestState,
  ExitInfo, DiagnosticList, DnsRecord, PendingLink, SchemeStatus,
  AppSettings,
  AppState,
  BuiltinDomainGroup,
  ConnectionInfo,
  ServicePreset,
  ServiceRouteRule,
  DailyTrafficRecord,
  DataDirInfo,
  EmergencyResult,
  LogEntry,
  NodeBaseValues,
  NodeItem,
  NodeOverride,
  NodeOverridePatch,
  NodeOverrideResult,
  ProxyTakeoverMode,
  RouteTestResult,
  RoutingConfig,
  RoutingMode,
  RuntimeStatus,
  SubscriptionRefreshResult,
  SwitchDataDirResult,
  UpdateInfo,
  UpdateProgress,
} from '../types'

interface WailsAppBinding {
  GetTrafficBreakdown?: (rangeKey: string, groupId?: string) => Promise<TrafficBreakdown>
  GetHotkeyStatus?: () => Promise<HotkeyStatusResult>
  UpdateHotkeys?: (keys: HotkeySettings) => Promise<HotkeyStatusResult>
  ExportBackup?: (options: BackupExportOptions) => Promise<BackupOperationResult>
  PickAndPreviewBackup?: () => Promise<BackupPreviewResult>
  RestoreBackup?: (path: string, mode: 'full' | 'rules_only') => Promise<BackupOperationResult>
  GetExitInfo?: (force: boolean) => Promise<ExitInfo>
  GetDnsRecords?: () => Promise<DiagnosticList<DnsRecord>>
  GetFailedConnections?: () => Promise<DiagnosticList<ConnectionInfo>>
  ClearDnsRecords?: () => Promise<void>
  ClearFailedConnections?: () => Promise<void>
  GetSpeedTestState?: () => Promise<SpeedTestState>
  CancelSpeedTest?: () => Promise<void>
  GetPendingDeepLink?: () => Promise<PendingLink | null>
  ConfirmPendingDeepLink?: (id: string, name: string) => Promise<number>
  DismissPendingDeepLink?: (id: string) => Promise<void>
  GetSchemeAssociationStatus?: () => Promise<SchemeStatus>
  SetClashSchemeAssociation?: (on: boolean) => Promise<void>
  GetState: () => Promise<AppState>
  GetRuntimeStatus: () => Promise<RuntimeStatus>
  GetConnections: () => Promise<ConnectionInfo[]>
  GetLogs: () => Promise<LogEntry[]>
  Connect: () => Promise<void>
  Disconnect: () => Promise<void>
  ImportContent: (name: string, content: string) => Promise<number>
  RefreshSubscription: (subId: string) => Promise<number>
  RefreshSubscriptionDetailed?: (subId: string) => Promise<SubscriptionRefreshResult>
  RefreshAllSubscriptions: () => Promise<number>
  RefreshAllSubscriptionsDetailed?: () => Promise<{ count: number; failures: string[] | null; unmatchedOverrideCount?: number }>
  RenameSubscription: (subId: string, newName: string) => Promise<void>
  UpdateSubscription: (subId: string, newName: string, newUrl: string) => Promise<void>
  DeleteSubscription: (subId: string) => Promise<void>
  SelectNode: (nodeId: string) => Promise<void>
  TogglePinNode: (nodeId: string) => Promise<void>
  DeleteNode: (nodeId: string) => Promise<void>
  UpdateNodeOverride?: (nodeId: string, patch: NodeOverridePatch) => Promise<NodeOverrideResult>
  ResetNodeOverride?: (nodeId: string) => Promise<NodeOverrideResult>
  TestLatencyAll: () => Promise<NodeItem[]>
  TestLatencyGroup: (subId: string) => Promise<NodeItem[]>
  TestAllNodes: () => Promise<NodeItem[]>
  TestSpeedGroup: (subId: string) => Promise<NodeItem[]>
  TestNode: (nodeId: string) => Promise<NodeItem>
  SelectFastestNode: () => Promise<string>
  SetRoutingMode: (mode: RoutingMode) => Promise<void>
  SetProxyTakeoverMode: (mode: ProxyTakeoverMode) => Promise<void>
  InstallTunHelper: () => Promise<void>
  UninstallTunHelper: () => Promise<void>
  RelaunchAsAdmin: () => Promise<void>
  UpdateRouting: (cfg: RoutingConfig) => Promise<void>
  QuickAddRule: (rawHost: string, action: string) => Promise<void>
  TestDomainRoute: (input: string) => Promise<RouteTestResult>
  GetBuiltinCNDomainGroups: () => Promise<BuiltinDomainGroup[]>
  GetBuiltinServicePresets?: () => Promise<ServicePreset[]>
  SetServiceRouteNode?: (serviceID: string, nodeID: string) => Promise<void>
  ListRunningProcesses: () => Promise<string[]>
  UpdateSettings: (settings: AppSettings) => Promise<void>
  GetLocalLANIP: () => Promise<string>
  EmergencyNetworkRecover: () => Promise<EmergencyResult>
  ExportSingBoxPreview: () => Promise<string>
  GetTrafficHistory: () => Promise<DailyTrafficRecord[]>
  ResetTrafficHistory: () => Promise<void>
  ResetGroupTrafficHistory: (groupId: string) => Promise<void>
  GetDataDirInfo: () => Promise<DataDirInfo>
  OpenDataDir: () => Promise<void>
  BrowseDataDir: () => Promise<string>
  SwitchDataDir: (newDir: string, migrateData: boolean) => Promise<SwitchDataDirResult>
  ResetDefaultDataDir: (migrateData: boolean) => Promise<SwitchDataDirResult>
  GetAppVersion: () => Promise<string>
  GetUpdateProgress: () => Promise<UpdateProgress>
  CheckForUpdate: () => Promise<UpdateInfo>
  DownloadAndInstallUpdate: () => Promise<void>
  OpenReleasePage: (url: string) => Promise<void>
}

declare global {
  interface Window {
    runtime?: { EventsOn: <T>(name: string, fn: (event: T) => void) => () => void }
    go?: {
      main?: {
        App?: WailsAppBinding
      }
    }
  }
}

export function isWailsRuntime(): boolean {
  return Boolean(window.go?.main?.App)
}

export function getWailsApp(): WailsAppBinding | null {
  return window.go?.main?.App ?? null
}

let mockHelper = true
const mockDefaultDir = 'C:\\Users\\Demo\\.elevenbox'
let mockDirectory = mockDefaultDir

const mockState: AppState = {
  selectedNodeId: 'demo-hk-01',
  nodes: [
    {
      id: 'demo-hk-01',
      name: '香港 IEPL 极速 01',
      protocol: 'vless',
      server: 'hk-iepl-01.example.com',
      port: 443,
      tls: true,
      network: 'tcp',
      subscriptionId: 'demo-sub-1',
      groupName: '高速专线',
      pinned: true,
      latencyMs: 36,
      speedBps: 18_400_000,
    },
    {
      id: 'demo-jp-02',
      name: '日本东京 BGP 02',
      protocol: 'hysteria2',
      server: 'jp-tyo-02.example.com',
      port: 443,
      tls: true,
      network: 'udp',
      subscriptionId: 'demo-sub-1',
      groupName: '高速专线',
      latencyMs: 58,
      speedBps: 24_200_000,
    },
    {
      id: 'demo-sg-03',
      name: '新加坡低延迟 03',
      protocol: 'trojan',
      server: 'sg-sin-03.example.com',
      port: 443,
      tls: true,
      network: 'ws',
      subscriptionId: 'demo-sub-1',
      groupName: '高速专线',
      latencyMs: 74,
      speedBps: 11_600_000,
    },
    {
      id: 'demo-us-04',
      name: '美国硅谷 AI 专线 04',
      protocol: 'vless',
      server: 'us-sjc-04.example.com',
      port: 443,
      tls: true,
      network: 'grpc',
      subscriptionId: 'demo-sub-1',
      groupName: '高速专线',
      latencyMs: 148,
      speedBps: 9_800_000,
    },
  ],
  subscriptions: [
    {
      id: 'demo-sub-1',
      name: '高速专线',
      url: 'https://sub.example.com/api/v1/client/subscribe',
      updatedAt: new Date(Date.now() - 3600_000 * 2).toISOString(),
      nodeCount: 4,
      usedUpload: 18 * 1024 * 1024 * 1024,
      usedDownload: 124 * 1024 * 1024 * 1024,
      totalTraffic: 500 * 1024 * 1024 * 1024,
      expireAt: Math.floor(Date.now() / 1000) + 60 * 86400,
    },
  ],
  routing: {
    mode: 'rule',
    ruleFinalAction: 'proxy',
    bypassLan: true,
    bypassCn: true,
    blockAds: true,
    customRules: [
      {
        id: 'rule-openai',
        enabled: true,
        matchType: 'domain_suffix',
        value: 'openai.com',
        action: 'proxy',
        note: 'AI 服务强制走代理',
      },
      {
        id: 'rule-github',
        enabled: true,
        matchType: 'domain_suffix',
        value: 'github.com',
        action: 'proxy',
        note: 'GitHub 加速访问',
      },
      {
        id: 'rule-cursor-proc',
        enabled: true,
        matchType: 'process_name',
        value: 'Cursor.exe',
        action: 'proxy',
        note: 'AI IDE 强制走代理',
      },
      {
        id: 'rule-local',
        enabled: true,
        matchType: 'domain_suffix',
        value: 'local',
        action: 'direct',
        note: '内网域名直连',
      },
      {
        id: 'rule-ads',
        enabled: true,
        matchType: 'domain_keyword',
        value: 'doubleclick',
        action: 'block',
        note: '屏蔽常见广告追踪',
      },
    ],
    serviceRoutes: [],
  },
  settings: {
    mixedPort: 7890,
    clashApiPort: 9090,
    systemProxy: true,
    tunEnabled: false,
    tunStack: 'gvisor',
    tunStrictRoute: false,
    proxyIPv6: true,
    ipv6Mode: 'block',
    autoHealthCheck: true,
    autoRollback: true,
    autoFailover: true,
    autoSelectBest: true,
    minimizeToTray: true,
    autoStart: true,
    autoConnectOnStart: true,
    autoCheckUpdate: true,
    autoRefreshSubs: true,
    allowLan: false,
    corePath: 'core/sing-box.exe',
    theme: 'light',
    logLevel: 'info',
  },
  trafficHistory: [
    {
      date: new Date(Date.now() - 86400_000 * 6).toISOString().slice(0, 10),
      upload: 35 * 1024 * 1024,
      download: 290 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 35 * 1024 * 1024, download: 290 * 1024 * 1024 },
      },
    },
    {
      date: new Date(Date.now() - 86400_000 * 5).toISOString().slice(0, 10),
      upload: 58 * 1024 * 1024,
      download: 440 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 58 * 1024 * 1024, download: 440 * 1024 * 1024 },
      },
    },
    {
      date: new Date(Date.now() - 86400_000 * 4).toISOString().slice(0, 10),
      upload: 49 * 1024 * 1024,
      download: 510 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 49 * 1024 * 1024, download: 510 * 1024 * 1024 },
      },
    },
    {
      date: new Date(Date.now() - 86400_000 * 3).toISOString().slice(0, 10),
      upload: 92 * 1024 * 1024,
      download: 780 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 92 * 1024 * 1024, download: 780 * 1024 * 1024 },
      },
    },
    {
      date: new Date(Date.now() - 86400_000 * 2).toISOString().slice(0, 10),
      upload: 42 * 1024 * 1024,
      download: 380 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 42 * 1024 * 1024, download: 380 * 1024 * 1024 },
      },
    },
    {
      date: new Date(Date.now() - 86400_000).toISOString().slice(0, 10),
      upload: 76 * 1024 * 1024,
      download: 620 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 76 * 1024 * 1024, download: 620 * 1024 * 1024 },
      },
    },
    {
      date: new Date().toISOString().slice(0, 10),
      upload: 24 * 1024 * 1024,
      download: 215 * 1024 * 1024,
      byGroup: {
        'demo-sub-1': { groupName: '高速专线', upload: 24 * 1024 * 1024, download: 215 * 1024 * 1024 },
      },
    },
  ],
}

const PREVIEW_SERVICE_PRESETS: ServicePreset[] = [
  { id: 'chatgpt', name: 'ChatGPT / OpenAI', badge: 'GPT', domains: ['openai.com', 'chatgpt.com', 'oaistatic.com', 'oaiusercontent.com', 'oai.com', 'sora.com', 'chatgpt.livekit.cloud', 'turn.livekit.cloud', 'featuregates.org', 'statsigapi.net'] },
  { id: 'claude', name: 'Claude / Anthropic', badge: 'CL', domains: ['claude.ai', 'anthropic.com', 'claudeusercontent.com'] },
  { id: 'gemini', name: 'Gemini / AI Studio', badge: 'GM', domains: ['gemini.google.com', 'aistudio.google.com', 'generativelanguage.googleapis.com', 'notebooklm.google.com'] },
  { id: 'grok', name: 'Grok / xAI', badge: 'GK', domains: ['grok.com', 'x.ai'] },
  { id: 'google', name: 'Google', badge: 'GG', domains: ['google.com', 'googleapis.com', 'gstatic.com', 'googleusercontent.com', 'g.co', 'goo.gl', 'google.com.hk'] },
  { id: 'cursor', name: 'Cursor / Copilot', badge: 'CU', domains: ['cursor.sh', 'cursor.com', 'githubcopilot.com', 'copilot.github.com'] },
  { id: 'youtube', name: 'YouTube', badge: 'YT', domains: ['youtube.com', 'youtu.be', 'googlevideo.com', 'ytimg.com', 'ggpht.com'] },
  { id: 'netflix', name: 'Netflix', badge: 'NF', domains: ['netflix.com', 'nflxvideo.net', 'nflximg.net', 'nflxext.com'] },
  { id: 'telegram', name: 'Telegram', badge: 'TG', domains: ['telegram.org', 't.me', 'telegra.ph', 'tdesktop.com'] },
  { id: 'x', name: 'X / Twitter', badge: 'X', domains: ['x.com', 'twitter.com', 'twimg.com', 't.co'] },
  { id: 'github', name: 'GitHub', badge: 'GH', domains: ['github.com', 'githubusercontent.com', 'githubassets.com'] },
]

function domainMatchesSuffix(domain: string, suffix: string): boolean {
  return domain === suffix || domain.endsWith('.' + suffix)
}

function previewPresetMoreSpecific(a: ServicePreset, b: ServicePreset): boolean {
  return a.domains.some((da) => b.domains.some((db) => da !== db && domainMatchesSuffix(da, db)))
}

function orderedPreviewRoutes(routes: ServiceRouteRule[]): ServiceRouteRule[] {
  return [...routes].sort((left, right) => {
    const a = PREVIEW_SERVICE_PRESETS.find((item) => item.id === left.serviceId)
    const b = PREVIEW_SERVICE_PRESETS.find((item) => item.id === right.serviceId)
    if (!a || !b) return 0
    if (previewPresetMoreSpecific(a, b)) return -1
    if (previewPresetMoreSpecific(b, a)) return 1
    if (a.id === 'google' && (b.id === 'gemini' || b.id === 'youtube')) return 1
    if (b.id === 'google' && (a.id === 'gemini' || a.id === 'youtube')) return -1
    return 0
  })
}

function matchPreviewServiceRoute(domain: string): RouteTestResult | null {
  const routes = orderedPreviewRoutes(mockState.routing.serviceRoutes ?? [])
  for (const route of routes) {
    if (!route.enabled) continue
    const preset = PREVIEW_SERVICE_PRESETS.find((item) => item.id === route.serviceId)
    if (!preset) continue
    if (!preset.domains.some((suffix) => domainMatchesSuffix(domain, suffix))) continue
    const bound = mockState.nodes.find((node) => node.id === route.nodeId)
    const selected = mockState.nodes.find((node) => node.id === mockState.selectedNodeId)
    const nodeName = bound?.name || (route.nodeId && route.nodeName ? `${route.nodeName}（已回退默认节点）` : selected?.name || '默认主节点')
    return {
      domain,
      action: 'proxy',
      reason: `专属线路 ${domain} · 命中「${preset.name}」→ 出口：${nodeName}`,
      serviceId: preset.id,
      serviceName: preset.name,
      nodeName,
    }
  }
  return null
}

function applyPreviewSceneFromQuery() {
  if (typeof window === 'undefined' || isWailsRuntime()) return
  const params = new URLSearchParams(window.location.search)
  const scene = params.get('ebScene')
  const theme = params.get('ebTheme')
  if (theme === 'dark' || theme === 'light') mockState.settings.theme = theme
  if (scene === 'empty') {
    mockState.routing.serviceRoutes = []
    return
  }
  if (scene === 'three' || scene === 'fallback') {
    const routes: ServiceRouteRule[] = [
      { serviceId: 'chatgpt', nodeId: 'demo-us-04', nodeName: '美国硅谷 AI 专线 04', subscriptionId: 'demo-sub-1', enabled: true },
      { serviceId: 'claude', nodeId: 'demo-jp-02', nodeName: '日本东京 BGP 02', subscriptionId: 'demo-sub-1', enabled: true },
      { serviceId: 'youtube', nodeId: 'demo-hk-01', nodeName: '香港 IEPL 极速 01', subscriptionId: 'demo-sub-1', enabled: true },
    ]
    if (scene === 'fallback') {
      routes[1] = { serviceId: 'claude', nodeId: 'offline-claude', nodeName: '日本东京 BGP 02', subscriptionId: 'demo-sub-1', enabled: true }
    }
    mockState.routing.serviceRoutes = routes
  }
}

applyPreviewSceneFromQuery()

let mockConnected = false
let mockStartedAt = 0
let mockUploadTotal = 18 * 1024 * 1024
let mockDownloadTotal = 142 * 1024 * 1024
let mockUpdateProgress: UpdateProgress = {
  status: 'idle',
  downloadedBytes: 0,
  totalBytes: 0,
  percent: 0,
  message: '',
}
const mockLogs: LogEntry[] = [
  {
    time: new Date().toTimeString().slice(0, 8),
    level: 'info',
    source: 'app',
    message: 'ElevenBox 前端预览模式已就绪（安装 Go + Wails 后将自动接入原生 sing-box 内核）',
  },
  {
    time: new Date().toTimeString().slice(0, 8),
    level: 'info',
    source: 'guard',
    message: '防断网护航模块已启用：连通性自检 + 自动回滚保护就绪',
  },
]

function pushMockLog(level: LogEntry['level'], source: string, message: string) {
  mockLogs.push({
    time: new Date().toTimeString().slice(0, 8),
    level,
    source,
    message,
  })
  if (mockLogs.length > 200) mockLogs.shift()
}

export const bridge = {
  async getState(): Promise<AppState> {
    const app = getWailsApp()
    if (app) {
      const s = await app.GetState()
      return {
        ...s,
        nodes: Array.isArray(s.nodes) ? s.nodes : [],
        subscriptions: Array.isArray(s.subscriptions) ? s.subscriptions : [],
        routing: {
          ...s.routing,
          customRules: Array.isArray(s.routing?.customRules) ? s.routing.customRules : [],
          serviceRoutes: Array.isArray(s.routing?.serviceRoutes) ? s.routing.serviceRoutes : [],
        },
        trafficHistory: Array.isArray(s.trafficHistory) ? s.trafficHistory : [],
      }
    }
    const cloned = structuredClone(mockState)
    cloned.routing.serviceRoutes = Array.isArray(cloned.routing.serviceRoutes) ? cloned.routing.serviceRoutes : []
    return cloned
  },

  async getRuntimeStatus(): Promise<RuntimeStatus> {
    const app = getWailsApp()
    if (app) return app.GetRuntimeStatus()

    const active = mockState.nodes.find((n) => n.id === mockState.selectedNodeId)
    const upSpeed = mockConnected ? Math.floor(45_000 + Math.random() * 240_000) : 0
    const downSpeed = mockConnected ? Math.floor(320_000 + Math.random() * 2_800_000) : 0
    if (mockConnected) {
      mockUploadTotal += upSpeed
      mockDownloadTotal += downSpeed
    }
    return {
      connected: mockConnected,
      connecting: false,
      coreInstalled: true,
      corePath: mockState.settings.corePath,
      activeNodeId: mockState.selectedNodeId,
      activeNodeName: active?.name ?? '未选择节点',
      routingMode: mockState.routing.mode,
      systemProxyOn: mockConnected && mockState.settings.systemProxy && !mockState.settings.tunEnabled,
      tunActive: mockConnected && mockState.settings.tunEnabled,
      isAdmin: false,
      helperInstalled: mockHelper,
      helperRunning: mockHelper,
      canUseTun: mockHelper,
      activeMixedPort: mockConnected ? mockState.settings.mixedPort : undefined,
      viaHelper: mockConnected && mockState.settings.tunEnabled && mockHelper,
      healthStatus: mockConnected ? 'healthy' : 'idle',
      uptimeSeconds: mockConnected ? Math.floor((Date.now() - mockStartedAt) / 1000) : 0,
      uploadSpeed: upSpeed,
      downloadSpeed: downSpeed,
      uploadTotal: mockUploadTotal,
      downloadTotal: mockDownloadTotal,
    }
  },

  async getConnections(): Promise<ConnectionInfo[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.GetConnections()
      if (!Array.isArray(list)) throw new Error('连接数据格式异常')
      return list
    }
    if (!mockConnected) return []
    const selectedId = mockState.selectedNodeId
    const chatgptRoute = (mockState.routing.serviceRoutes ?? []).find((route) => route.serviceId === 'chatgpt' && route.enabled)
    const chatgptNodeId = chatgptRoute?.nodeId || selectedId
    return [
      {
        id: 'c-1',
        host: 'api.github.com',
        destination: '140.82.114.6:443',
        network: 'TCP',
        rule: 'domain_suffix: github.com',
        chain: `node-${selectedId} → proxy`,
        upload: 128_400,
        download: 2_840_200,
        start: new Date().toISOString(),
      },
      {
        id: 'c-2',
        host: 'chatgpt.com',
        destination: '104.18.32.47:443',
        network: 'TCP',
        rule: 'domain_suffix: openai.com',
        chain: chatgptRoute?.nodeId ? `node-${chatgptNodeId} → scene-chatgpt` : `node-${selectedId} → proxy`,
        upload: 64_100,
        download: 1_120_000,
        start: new Date().toISOString(),
      },
      {
        id: 'c-3',
        host: 'www.bilibili.com',
        destination: '119.29.29.29:443',
        network: 'TCP',
        rule: 'CN 直连规则',
        chain: 'direct',
        upload: 24_800,
        download: 8_420_000,
        start: new Date().toISOString(),
      },
    ]
  },

  async getLogs(): Promise<LogEntry[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.GetLogs()
      return Array.isArray(list) ? list : []
    }
    return [...mockLogs]
  },

  async connect(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.Connect()
    if (!mockState.nodes.length) throw new Error('请先导入节点')
    await new Promise((r) => setTimeout(r, 450))
    mockConnected = true
    mockStartedAt = Date.now()
    const active = mockState.nodes.find((n) => n.id === mockState.selectedNodeId)
    pushMockLog('info', 'core', `已连接至节点 ${active?.name ?? '默认节点'}，系统代理 127.0.0.1:${mockState.settings.mixedPort}`)
    if (mockState.settings.autoHealthCheck) {
      pushMockLog('info', 'guard', '防断网连通性自检通过（延迟正常，无路由回环）')
    }
  },

  async disconnect(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.Disconnect()
    mockConnected = false
    pushMockLog('info', 'guard', '已断开代理并恢复系统直连网络')
  },

  async importContent(name: string, content: string): Promise<number> {
    const app = getWailsApp()
    if (app) return app.ImportContent(name, content)
    const lines = content
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean)
    if (!lines.length || !(/^(https?|vless|vmess|trojan|ss|hy2|hysteria2):\/\/\S+/i.test(lines[0]) ||
        /"outbounds"\s*:|(?:proxies|proxy-providers):/.test(content))) {
      throw new Error('预览仅模拟分享链接、远程订阅、Clash YAML 或 sing-box JSON')
    }
    const id = `imported-${Date.now()}`
    const subId = `sub-${Date.now()}`
    const groupName = name.trim() || `分组 ${mockState.subscriptions.length + 1}`
    mockState.subscriptions.unshift({
      id: subId,
      name: groupName,
      url: lines[0].startsWith('http') ? lines[0] : '',
      updatedAt: new Date().toISOString(),
      nodeCount: 1,
    })
    mockState.nodes.unshift({
      id,
      name: name.trim() || `导入节点 ${mockState.nodes.length + 1}`,
      protocol: lines[0].startsWith('hy2://') || lines[0].startsWith('hysteria2://')
        ? 'hysteria2'
        : lines[0].startsWith('trojan://')
          ? 'trojan'
          : lines[0].startsWith('vmess://')
            ? 'vmess'
            : lines[0].startsWith('ss://')
              ? 'shadowsocks'
              : 'vless',
      server: 'imported.node.example',
      port: 443,
      tls: true,
      network: 'tcp',
      subscriptionId: subId,
      groupName,
      latencyMs: 0,
      speedBps: 0,
    })
    if (!mockState.selectedNodeId) mockState.selectedNodeId = id
    pushMockLog('info', 'sub', '预览模式：已模拟导入一个节点')
    return 1
  },

  async refreshSubscription(subId: string): Promise<number> {
    const app = getWailsApp()
    if (app) {
      if (app.RefreshSubscriptionDetailed) {
        const result = await app.RefreshSubscriptionDetailed(subId)
        return Number(result?.count ?? 0)
      }
      return app.RefreshSubscription(subId)
    }
    await new Promise((r) => setTimeout(r, 350))
    const sub = mockState.subscriptions.find((s) => s.id === subId)
    if (!sub) throw new Error('未找到该分组')
    sub.updatedAt = new Date().toISOString()
    return sub.nodeCount
  },

  async refreshSubscriptionDetailed(subId: string): Promise<SubscriptionRefreshResult> {
    const app = getWailsApp()
    if (app) {
      if (app.RefreshSubscriptionDetailed) {
        const result = await app.RefreshSubscriptionDetailed(subId)
        return {
          count: Number(result?.count ?? 0),
          unmatchedOverrideCount: Number(result?.unmatchedOverrideCount ?? 0),
        }
      }
      return { count: await app.RefreshSubscription(subId), unmatchedOverrideCount: 0 }
    }
    await new Promise((r) => setTimeout(r, 350))
    const sub = mockState.subscriptions.find((s) => s.id === subId)
    if (!sub) throw new Error('未找到该分组')
    sub.updatedAt = new Date().toISOString()
    return { count: sub.nodeCount, unmatchedOverrideCount: 0 }
  },

  async refreshAllSubscriptions(): Promise<{ count: number; failures?: string[]; unmatchedOverrideCount?: number }> {
    const app = getWailsApp()
    if (app?.RefreshAllSubscriptionsDetailed) {
      const { count, failures, unmatchedOverrideCount } = await app.RefreshAllSubscriptionsDetailed()
      return { count, failures: failures ?? [], unmatchedOverrideCount: Number(unmatchedOverrideCount ?? 0) }
    }
    if (app) return { count: await app.RefreshAllSubscriptions() }
    return { count: mockState.nodes.length, failures: [] }
  },

  async renameSubscription(subId: string, newName: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.RenameSubscription(subId, newName)
    const sub = mockState.subscriptions.find((s) => s.id === subId)
    if (sub) sub.name = newName
    mockState.nodes.forEach((n) => {
      if (n.subscriptionId === subId) n.groupName = newName
    })
    mockState.trafficHistory.forEach((rec) => {
      if (rec.byGroup && rec.byGroup[subId]) {
        rec.byGroup[subId].groupName = newName
      }
    })
  },

  async updateSubscription(subId: string, newName: string, newUrl: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.UpdateSubscription(subId, newName, newUrl)
    const sub = mockState.subscriptions.find((s) => s.id === subId)
    if (sub) {
      sub.name = newName
      sub.url = newUrl
    }
    mockState.nodes.forEach((n) => {
      if (n.subscriptionId === subId) n.groupName = newName
    })
    mockState.trafficHistory.forEach((rec) => {
      if (rec.byGroup && rec.byGroup[subId]) {
        rec.byGroup[subId].groupName = newName
      }
    })
  },

  async deleteSubscription(subId: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.DeleteSubscription(subId)
    mockState.subscriptions = mockState.subscriptions.filter((s) => s.id !== subId)
    mockState.nodes = mockState.nodes.filter((n) => n.subscriptionId !== subId)
    if (!mockState.nodes.some((n) => n.id === mockState.selectedNodeId)) {
      mockState.selectedNodeId = mockState.nodes[0]?.id ?? ''
    }
  },

  async selectNode(nodeId: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.SelectNode(nodeId)
    mockState.selectedNodeId = nodeId
    const target = mockState.nodes.find((n) => n.id === nodeId)
    pushMockLog('info', 'app', `已切换节点为：${target?.name ?? nodeId}`)
  },

  async togglePinNode(nodeId: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.TogglePinNode(nodeId)
    const target = mockState.nodes.find((n) => n.id === nodeId)
    if (target) target.pinned = !target.pinned
  },

  async deleteNode(nodeId: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.DeleteNode(nodeId)
    mockState.nodes = mockState.nodes.filter((n) => n.id !== nodeId)
    if (mockState.selectedNodeId === nodeId) {
      mockState.selectedNodeId = mockState.nodes[0]?.id ?? ''
    }
  },

  async updateNodeOverride(nodeId: string, patch: NodeOverridePatch): Promise<NodeOverrideResult> {
    const app = getWailsApp()
    if (app) {
      if (!app.UpdateNodeOverride) throw new Error('当前桌面版本不支持节点配置编辑')
      return app.UpdateNodeOverride(nodeId, patch)
    }
    const node = mockState.nodes.find((n) => n.id === nodeId)
    if (!node) throw new Error('未找到该节点')
    const subId = node.subscriptionId ?? ''
    const base: NodeBaseValues = mockState.baseValues?.[nodeId] ?? {
      name: node.name,
      server: node.server,
      port: node.port,
      sni: node.sni ?? '',
      host: node.host ?? '',
    }
    if (!mockState.baseValues) mockState.baseValues = {}
    mockState.baseValues[nodeId] = base
    const overrides: Record<string, Record<string, NodeOverride>> = mockState.nodeOverrides ?? {}
    const scope = { ...(overrides[subId] ?? {}) }
    let current: NodeOverride = { ...(scope[nodeId] ?? {}) }
    const has = (key: keyof NodeOverridePatch) => Object.prototype.hasOwnProperty.call(patch, key)
    const assign = <K extends keyof NodeOverride>(key: K, value: NodeOverride[K] | undefined | null) => {
      if (!has(key as keyof NodeOverridePatch)) return
      if (value === null || value === undefined) delete current[key]
      else current[key] = value as NodeOverride[K]
    }
    assign('name', patch.name)
    assign('server', patch.server)
    assign('port', patch.port)
    assign('sni', patch.sni)
    assign('host', patch.host)
    if (Object.keys(current).length === 0) {
      delete scope[nodeId]
    } else {
      scope[nodeId] = current
    }
    if (Object.keys(scope).length === 0) delete overrides[subId]
    else overrides[subId] = scope
    mockState.nodeOverrides = Object.keys(overrides).length ? overrides : undefined
    Object.assign(node, {
      name: current.name ?? base.name,
      server: current.server ?? base.server,
      port: current.port ?? base.port,
      sni: current.sni !== undefined ? current.sni : base.sni,
      host: current.host !== undefined ? current.host : base.host,
    })
    return { ok: true, reconnected: false, node: structuredClone(node) }
  },

  async resetNodeOverride(nodeId: string): Promise<NodeOverrideResult> {
    const app = getWailsApp()
    if (app) {
      if (!app.ResetNodeOverride) throw new Error('当前桌面版本不支持节点配置编辑')
      return app.ResetNodeOverride(nodeId)
    }
    const node = mockState.nodes.find((n) => n.id === nodeId)
    if (!node) throw new Error('未找到该节点')
    const subId = node.subscriptionId ?? ''
    const base = mockState.baseValues?.[nodeId]
    if (mockState.nodeOverrides?.[subId]) {
      delete mockState.nodeOverrides[subId][nodeId]
      if (Object.keys(mockState.nodeOverrides[subId]).length === 0) delete mockState.nodeOverrides[subId]
      if (Object.keys(mockState.nodeOverrides).length === 0) mockState.nodeOverrides = undefined
    }
    if (base) {
      Object.assign(node, {
        name: base.name,
        server: base.server,
        port: base.port,
        sni: base.sni ?? '',
        host: base.host ?? '',
      })
    }
    return { ok: true, reconnected: false, node: structuredClone(node) }
  },

  async testLatencyGroup(subId: string): Promise<NodeItem[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.TestLatencyGroup(subId)
      return Array.isArray(list) ? list : []
    }
    await new Promise((r) => setTimeout(r, 350))
    mockState.nodes = mockState.nodes.map((n) =>
      subId === 'all' || n.subscriptionId === subId
        ? { ...n, latencyMs: Math.floor(28 + Math.random() * 140) }
        : n,
    )
    return structuredClone(mockState.nodes)
  },

  async testSpeedGroup(subId: string): Promise<NodeItem[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.TestSpeedGroup(subId)
      return Array.isArray(list) ? list : []
    }
    await new Promise((r) => setTimeout(r, 600))
    mockState.nodes = mockState.nodes.map((n) =>
      subId === 'all' || n.subscriptionId === subId
        ? {
            ...n,
            latencyMs: Math.floor(28 + Math.random() * 140),
            speedBps: Math.floor(4_000_000 + Math.random() * 22_000_000),
          }
        : n,
    )
    return structuredClone(mockState.nodes)
  },

  async testAllNodes(): Promise<NodeItem[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.TestAllNodes()
      return Array.isArray(list) ? list : []
    }
    await new Promise((r) => setTimeout(r, 600))
    mockState.nodes = mockState.nodes.map((n) => ({
      ...n,
      latencyMs: Math.floor(28 + Math.random() * 140),
      speedBps: Math.floor(4_000_000 + Math.random() * 22_000_000),
    }))
    pushMockLog('info', 'speedtest', `已完成 ${mockState.nodes.length} 个节点的延迟与真实网速测试`)
    return structuredClone(mockState.nodes)
  },

  async testNode(nodeId: string): Promise<NodeItem> {
    const app = getWailsApp()
    if (app) return app.TestNode(nodeId)
    await new Promise((r) => setTimeout(r, 450))
    const idx = mockState.nodes.findIndex((n) => n.id === nodeId)
    if (idx < 0) throw new Error('节点不存在')
    mockState.nodes[idx] = {
      ...mockState.nodes[idx],
      latencyMs: Math.floor(28 + Math.random() * 140),
      speedBps: Math.floor(5_000_000 + Math.random() * 20_000_000),
    }
    return structuredClone(mockState.nodes[idx])
  },

  async setProxyTakeoverMode(mode: ProxyTakeoverMode): Promise<void> {
    const app = getWailsApp()
    if (app) return app.SetProxyTakeoverMode(mode)
    if (mode === 'tun') mockHelper = true
    mockState.settings.systemProxy = mode === 'system'
    mockState.settings.tunEnabled = mode === 'tun'
    pushMockLog('info', 'app', `接管模式已切换为：${mode === 'tun' ? 'TUN 全局接管' : mode === 'system' ? '系统代理' : '仅本地端口'}`)
  },

  async installTunHelper(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.InstallTunHelper()
    mockHelper = true
    pushMockLog('info', 'helper', '预览模式：TUN 后台护航服务已就绪')
  },

  async uninstallTunHelper(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.UninstallTunHelper()
    mockHelper = false
    if (mockState.settings.tunEnabled) {
      mockConnected = false
      mockState.settings.tunEnabled = false
      mockState.settings.systemProxy = true
    }
    pushMockLog('info', 'helper', '预览模式：已卸载 TUN 后台护航服务')
  },

  async relaunchAsAdmin(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.RelaunchAsAdmin()
    pushMockLog('info', 'app', '预览模式无需管理员重启')
  },

  async selectFastestNode(): Promise<string> {
    const app = getWailsApp()
    if (app) return app.SelectFastestNode()
    const tested = await this.testAllNodes()
    const sorted = [...tested].filter((n) => n.latencyMs > 0).sort((a, b) => a.latencyMs - b.latencyMs)
    if (!sorted[0]) throw new Error('暂无可连通节点')
    mockState.selectedNodeId = sorted[0].id
    pushMockLog('info', 'speedtest', `已自动优选最快节点：${sorted[0].name} (${sorted[0].latencyMs} ms)`)
    return sorted[0].id
  },

  async setRoutingMode(mode: RoutingMode): Promise<void> {
    const app = getWailsApp()
    if (app) return app.SetRoutingMode(mode)
    mockState.routing.mode = mode
    pushMockLog('info', 'routing', `分流模式已切换为：${mode}`)
  },

  async updateRouting(cfg: RoutingConfig): Promise<void> {
    const app = getWailsApp()
    if (app) return app.UpdateRouting(cfg)
    mockState.routing = structuredClone(cfg)
    pushMockLog('info', 'routing', '可视化分流规则已更新并重新编译')
  },

  async quickAddRule(rawHost: string, action: 'direct' | 'proxy' | 'block'): Promise<void> {
    const app = getWailsApp()
    if (app) return app.QuickAddRule(rawHost, action)
    const clean = rawHost.trim().toLowerCase()
    mockState.routing.customRules.unshift({
      id: `rule-${Date.now()}`,
      enabled: true,
      matchType: 'domain_suffix',
      value: clean,
      action,
      note: '实时诊断快捷添加',
    })
  },

  async getLocalLanIp(): Promise<string> {
    const app = getWailsApp()
    if (app) return app.GetLocalLANIP()
    return '192.168.1.108'
  },

  async testDomainRoute(input: string): Promise<RouteTestResult> {
    const app = getWailsApp()
    if (app) return app.TestDomainRoute(input)
    const domain = input.trim().replace(/^https?:\/\//i, '').split('/')[0].toLowerCase()
    if (!domain) return { domain: '', action: 'unknown', reason: '请输入有效域名' }
    const { mode, customRules, bypassCn, ruleFinalAction } = mockState.routing
    if (mode === 'direct') return { domain, action: 'direct', reason: '仅直连模式' }
    const customMatch = (action?: string) => customRules.find(r => r.enabled && (!action || r.action === action) && (
      (r.matchType === 'domain_suffix' && (domain === r.value || domain.endsWith('.' + r.value))) ||
      (r.matchType === 'domain' && domain === r.value) ||
      (r.matchType === 'domain_keyword' && domain.includes(r.value))
    ))
    const highPriority = customMatch('direct') || customMatch('block')
    if (highPriority) return { domain, action: highPriority.action, reason: '命中自定义规则' }
    const serviceHit = matchPreviewServiceRoute(domain)
    if (serviceHit) return serviceHit
    const proxyMatch = customMatch('proxy')
    if (proxyMatch) return { domain, action: proxyMatch.action, reason: '命中自定义规则' }
    if (mode === 'global') return { domain, action: 'proxy', reason: '全局代理模式' }
    const direct = ruleFinalAction === 'direct' || (bypassCn && /(^|\.)(cn|baidu\.com|qq\.com|qqmail\.com|tencent\.com)$/.test(domain))
    return { domain, action: direct ? 'direct' : 'proxy', reason: '预览模式估算' }
  },

  async listRunningProcesses(): Promise<string[]> {
    const app = getWailsApp()
    if (app) return app.ListRunningProcesses()
    return ['chrome.exe', 'msedge.exe', 'Cursor.exe', 'Code.exe', 'git.exe', 'steam.exe']
  },

  async getBuiltinServicePresets(): Promise<ServicePreset[]> {
    const app = getWailsApp()
    if (app?.GetBuiltinServicePresets) return app.GetBuiltinServicePresets()
    return PREVIEW_SERVICE_PRESETS.map((preset) => ({ ...preset, domains: [...preset.domains] }))
  },

  async setServiceRouteNode(serviceID: string, nodeID: string): Promise<void> {
    const app = getWailsApp()
    if (app?.SetServiceRouteNode) return app.SetServiceRouteNode(serviceID, nodeID)
    const routes = mockState.routing.serviceRoutes ?? []
    const route = routes.find((item) => item.serviceId === serviceID)
    if (!route) throw new Error('尚未添加该专属线路')
    const node = mockState.nodes.find((item) => item.id === nodeID)
    if (nodeID && !node) throw new Error('未找到该节点')
    route.nodeId = nodeID
    route.nodeName = node?.name
    route.subscriptionId = node?.subscriptionId
  },

  async getBuiltinCNDomainGroups(): Promise<BuiltinDomainGroup[]> {
    const app = getWailsApp()
    if (app) return app.GetBuiltinCNDomainGroups()
    return [
      { category: '大陆顶级域名', domains: ['cn'] },
      {
        category: '腾讯 / QQ / 微信系',
        domains: ['qq.com', 'qqmail.com', 'qzone.com', 'weixin.qq.com', 'wechat.com', 'tencent.com', 'qcloud.com'],
      },
      { category: '百度系', domains: ['baidu.com', 'bdstatic.com', 'bcebos.com'] },
      { category: '阿里 / 淘宝 / 支付宝系', domains: ['taobao.com', 'tmall.com', 'aliyun.com', 'alipay.com'] },
    ]
  },

  async updateSettings(settings: AppSettings): Promise<void> {
    const app = getWailsApp()
    if (app) return app.UpdateSettings(settings)
    mockState.settings = structuredClone(settings)
    pushMockLog('info', 'settings', '系统设置已保存')
  },

  async emergencyNetworkRecover(): Promise<EmergencyResult> {
    const app = getWailsApp()
    if (app) return app.EmergencyNetworkRecover()
    mockConnected = false
    const result: EmergencyResult = {
      success: true,
      actions: [
        '已强制停止内核并释放虚拟网卡',
        '已清除系统代理配置并恢复直连',
        '已刷新系统 DNS 缓存',
      ],
      message: '网络状态已恢复正常（代理已清除、DNS 已刷新）',
    }
    pushMockLog('warn', 'guard', '已执行一键网络急救：' + result.message)
    return result
  },

  async exportSingBoxPreview(): Promise<string> {
    const app = getWailsApp()
    if (app) return safePreview(await app.ExportSingBoxPreview())
    const active = mockState.nodes.find((n) => n.id === mockState.selectedNodeId) ?? mockState.nodes[0]
    return JSON.stringify(
      {
        log: { level: mockState.settings.logLevel, timestamp: true },
        inbounds: [
          { type: 'mixed', tag: 'mixed-in', listen: '127.0.0.1', listen_port: mockState.settings.mixedPort },
          ...(mockState.settings.tunEnabled
            ? [{ type: 'tun', tag: 'tun-in', stack: mockState.settings.tunStack, auto_route: true, strict_route: mockState.settings.tunStrictRoute }]
            : []),
        ],
        outbounds: [
          { tag: 'proxy', type: active?.protocol ?? 'vless', server: active?.server, server_port: active?.port },
          { tag: 'direct', type: 'direct' },
        ],
        route: {
          auto_detect_interface: true,
          mode_preset: mockState.routing.mode,
          custom_rules_count: mockState.routing.customRules.filter((r) => r.enabled).length,
          final: mockState.routing.mode === 'direct' ? 'direct' : 'proxy',
        },
      },
      null,
      2,
    )
  },

  async getTrafficHistory(): Promise<DailyTrafficRecord[]> {
    const app = getWailsApp()
    if (app) {
      const list = await app.GetTrafficHistory()
      return Array.isArray(list) ? list : []
    }
    return structuredClone(mockState.trafficHistory)
  },

  async resetTrafficHistory(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.ResetTrafficHistory()
    mockState.trafficHistory = []
  },

  async resetGroupTrafficHistory(groupId: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.ResetGroupTrafficHistory(groupId)
    mockState.trafficHistory = mockState.trafficHistory
      .map((rec) => {
        const bucket = rec.byGroup?.[groupId]
        if (!bucket) return rec
        const nextByGroup = { ...rec.byGroup }
        delete nextByGroup[groupId]
        return {
          ...rec,
          upload: Math.max(0, rec.upload - bucket.upload),
          download: Math.max(0, rec.download - bucket.download),
          byGroup: nextByGroup,
        }
      })
      .filter((rec) => Object.keys(rec.byGroup ?? {}).length > 0 || rec.upload > 0 || rec.download > 0)
  },

  async getDataDirInfo(): Promise<DataDirInfo> {
    const app = getWailsApp()
    if (app) return app.GetDataDirInfo()
    return {
      currentDir: mockDirectory,
      defaultDir: mockDefaultDir,
      stateFilePath: mockDirectory + '\\state.json',
      isCustom: mockDirectory !== mockDefaultDir,
    }
  },

  async openDataDir(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.OpenDataDir()
  },

  async browseDataDir(): Promise<string> {
    const app = getWailsApp()
    if (app) return app.BrowseDataDir()
    return 'D:\\ElevenBoxData'
  },

  async switchDataDir(newDir: string, migrateData: boolean): Promise<SwitchDataDirResult> {
    const app = getWailsApp()
    if (app) return app.SwitchDataDir(newDir, migrateData)
    const previousDir = mockDirectory
    mockDirectory = newDir
    return {
      success: true,
      newDir,
      previousDir,
      migrated: migrateData,
      message: `预览模式：数据目录已切换至 ${newDir}`,
    }
  },

  async resetDefaultDataDir(migrateData: boolean): Promise<SwitchDataDirResult> {
    const app = getWailsApp()
    if (app) return app.ResetDefaultDataDir(migrateData)
    return this.switchDataDir(mockDefaultDir, migrateData)
  },

  async getAppVersion(): Promise<string> {
    const app = getWailsApp()
    if (app) return app.GetAppVersion()
    return 'v0.5.16'
  },

  async getUpdateProgress(): Promise<UpdateProgress> {
    const app = getWailsApp()
    if (app) return app.GetUpdateProgress()
    return structuredClone(mockUpdateProgress)
  },

  async checkForUpdate(): Promise<UpdateInfo> {
    const app = getWailsApp()
    if (app) return app.CheckForUpdate()
    await new Promise((r) => setTimeout(r, 400))
    const info: UpdateInfo = {
      currentVersion: 'v0.1.0',
      latestVersion: 'v0.2.0',
      hasUpdate: true,
      releaseName: 'ElevenBox v0.2.0 (Windows 免安装版)',
      releaseNotes: '### 更新亮点\n- 新增 GitHub Releases 在线检查与一键自动更新\n- 自动校验 SHA-256 完整性并无缝重启',
      releaseUrl: 'https://github.com/JiayuanHe/ElevenBox/releases/tag/v0.2.0',
      publishedAt: new Date().toISOString(),
      assetName: 'ElevenBox.exe',
      downloadUrl: 'https://github.com/JiayuanHe/ElevenBox/releases/download/v0.2.0/ElevenBox.exe',
      assetSize: 22 * 1024 * 1024,
      checkedAt: new Date().toISOString(),
    }
    mockUpdateProgress = {
      status: 'available',
      downloadedBytes: 0,
      totalBytes: info.assetSize,
      percent: 0,
      message: `发现新版本 ${info.latestVersion}`,
      info,
    }
    return info
  },

  async downloadAndInstallUpdate(): Promise<void> {
    const app = getWailsApp()
    if (app) return app.DownloadAndInstallUpdate()
    const total = mockUpdateProgress.info?.assetSize ?? 22 * 1024 * 1024
    mockUpdateProgress = {
      ...mockUpdateProgress,
      status: 'downloading',
      downloadedBytes: Math.floor(total * 0.4),
      totalBytes: total,
      percent: 40,
      message: '预览模式：正在模拟下载更新包...',
    }
    setTimeout(() => {
      mockUpdateProgress = {
        ...mockUpdateProgress,
        status: 'up_to_date',
        downloadedBytes: total,
        totalBytes: total,
        percent: 100,
        message: '预览模式：模拟更新流程已完成',
      }
    }, 1200)
  },

  async openReleasePage(url: string): Promise<void> {
    const app = getWailsApp()
    if (app) return app.OpenReleasePage(url)
    window.open(url || 'https://github.com/JiayuanHe/ElevenBox/releases', '_blank', 'noopener,noreferrer')
  },
}
