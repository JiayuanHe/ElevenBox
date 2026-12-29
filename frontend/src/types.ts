export type RoutingMode = 'rule' | 'global' | 'direct'
export type ProxyTakeoverMode = 'system' | 'tun' | 'local'
export type RuleAction = 'proxy' | 'direct' | 'block'
export type RuleMatchType =
  | 'domain_suffix'
  | 'domain_keyword'
  | 'domain'
  | 'ip_cidr'
  | 'process_name'

export interface NodeItem {
  id: string
  name: string
  protocol: string
  server: string
  port: number
  uuid?: string
  password?: string
  method?: string
  alterId?: number
  flow?: string
  network?: string
  path?: string
  host?: string
  serviceName?: string
  tls: boolean
  sni?: string
  fingerprint?: string
  realityPubKey?: string
  realityShortId?: string
  allowInsecure?: boolean
  alpn?: string[]
  obfs?: string
  obfsPassword?: string
  extra?: Record<string, string>
  subscriptionId?: string
  groupName?: string
  pinned?: boolean
  latencyMs: number
  speedBps: number
}

export interface NodeOverride {
  name?: string
  server?: string
  port?: number
  sni?: string
  host?: string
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
  reconnected: boolean
  node?: NodeItem
  hasOverride?: boolean
  error?: string
}

export interface NodeBaseValues {
  name: string
  server: string
  port: number
  sni?: string
  host?: string
}

export interface SubscriptionRefreshResult {
  count: number
  unmatchedOverrideCount: number
}

export interface SubscriptionItem {
  id: string
  name: string
  url: string
  updatedAt: string
  nodeCount: number
  usedUpload?: number
  usedDownload?: number
  totalTraffic?: number
  expireAt?: number
}

export interface RoutingRule {
  id: string
  enabled: boolean
  matchType: RuleMatchType
  value: string
  action: RuleAction
  note?: string
}

export interface ServiceRouteRule {
  serviceId: string
  nodeId: string
  nodeName?: string
  subscriptionId?: string
  enabled: boolean
}

export interface ServicePreset {
  id: string
  name: string
  badge: string
  domains: string[]
}

export interface RoutingConfig {
  mode: RoutingMode
  ruleFinalAction?: 'proxy' | 'direct'
  bypassLan: boolean
  bypassCn: boolean
  blockAds: boolean
  customRules: RoutingRule[]
  serviceRoutes?: ServiceRouteRule[]
}

export type AccentColor = 'swiss' | 'glacier' | 'emerald'

export function normalizeAccentColor(raw?: string): AccentColor {
  if (raw === 'emerald') return 'emerald'
  if (raw === 'glacier' || raw === 'sky' || raw === 'indigo') return 'glacier'
  return 'swiss'
}
export type ReducedMotionMode = 'system' | 'on' | 'off'
export interface HotkeySettings { toggleConnect?: string; cycleRoutingMode?: string }
interface HotkeyActionStatus { accelerator: string; registered: boolean; error?: string }
export interface HotkeyStatusResult {
  supported: boolean
  toggleConnect: HotkeyActionStatus
  cycleRoutingMode: HotkeyActionStatus
}
export interface BackupExportOptions {
  mode: 'full' | 'sanitized_template'
  includeTrafficHistory: boolean
}
export interface BackupOperationResult {
  cancelled?: boolean
  success: boolean
  filePath?: string
  rollbackBackupPath?: string
  requiresReconnect?: boolean
  message: string
}
export interface BackupPreviewResult {
  cancelled?: boolean
  valid: boolean
  filePath?: string
  schemaVersion?: number
  appVersion?: string
  exportedAt?: string
  mode?: BackupExportOptions['mode']
  subscriptionCount: number
  nodeCount: number
  customRuleCount: number
  trafficDayCount: number
  error?: string
}
export interface TrafficRankItem {
  key: string
  label: string
  upload: number
  download: number
  total: number
  appIcon?: string
}
export interface TrafficBreakdown {
  proxyTopApps?: TrafficRankItem[]
  proxyTopDomains?: TrafficRankItem[]
  proxyRanksIncomplete?: boolean
  rangeKey: string
  groupId: string
  hasBreakdown: boolean
  isApproximate: boolean
  proxyUpload: number
  proxyDownload: number
  directUpload: number
  directDownload: number
  unattributedUpload: number
  unattributedDownload: number
  topApps: TrafficRankItem[]
  topDomains: TrafficRankItem[]
  topNodes: TrafficRankItem[]
}
export interface AppSettings {
  accentColor?: AccentColor
  reducedMotion?: ReducedMotionMode
  hotkeys?: HotkeySettings
  autoProbeExitInfo?: boolean
  associateClashScheme?: boolean
  mixedPort: number
  clashApiPort: number
  systemProxy: boolean
  tunEnabled: boolean
  tunStack: 'gvisor' | 'mixed' | 'system'
  tunStrictRoute: boolean
  proxyIPv6?: boolean
  ipv6Mode?: 'block' | 'proxy' | 'off'
  autoHealthCheck: boolean
  autoRollback: boolean
  autoFailover: boolean
  autoSelectBest: boolean
  minimizeToTray: boolean
  autoStart: boolean
  autoConnectOnStart: boolean
  autoCheckUpdate: boolean
  autoRefreshSubs: boolean
  allowLan: boolean
  corePath: string
  theme: 'dark' | 'light'
  logLevel: string
}

export interface GroupTrafficBucket {
  proxy?: { upload: number; download: number }
  detailBytes?: number
  groupName: string
  upload: number
  download: number
}

export interface DailyTrafficRecord {
  proxy?: { upload: number; download: number }
  detailBytes?: number
  date: string
  upload: number
  download: number
  byGroup: Record<string, GroupTrafficBucket>
}

export interface DataDirInfo {
  currentDir: string
  defaultDir: string
  stateFilePath: string
  isCustom: boolean
}

export interface SwitchDataDirResult {
  success: boolean
  newDir: string
  previousDir: string
  migrated: boolean
  message: string
}

export interface AppState {
  selectedNodeId: string
  nodes: NodeItem[]
  subscriptions: SubscriptionItem[]
  routing: RoutingConfig
  settings: AppSettings
  trafficHistory: DailyTrafficRecord[]
  nodeOverrides?: Record<string, Record<string, NodeOverride>>
  baseValues?: Record<string, NodeBaseValues>
}

export interface ExitInfo {
  status: 'idle' | 'ok' | 'error'
  viaProxy: boolean
  provider?: string
  ip?: string
  countryCode?: string
  countryName?: string
  region?: string
  latencyMs?: number
  checkedAt?: string
  nodeId?: string
  error?: string
}
export interface DiagnosticList<T> {
  items: T[]
  limitedCoverage: boolean
  available: boolean
  source: 'log' | 'snapshot'
  error?: string
  lastUpdatedAt?: string
}
export interface DnsRecord {
  id: string
  time: string
  domain: string
  qtype: string
  answers: string[]
  status: 'ok' | 'error'
  source: 'log'
  error?: string
  latencyMs?: number
  server?: string
}
export interface SpeedTestState {
  taskId: string
  kind: 'latency' | 'speed' | ''
  completed: number
  total: number
  cancelled: boolean
  running: boolean
}
export type SpeedTask = Omit<SpeedTestState, 'kind' | 'cancelled' | 'running'> & { kind: 'latency' | 'speed'; cancelled?: boolean; running?: boolean }
export type SpeedProgress = SpeedTask & { nodeId: string; latencyMs?: number; speedBps?: number; error?: string }
export interface PendingLink {
  pendingId: string
  scheme: string
  maskedUrl: string
  host: string
  suggestedName?: string
  receivedAt: string
}
export interface SchemeStatus {
  elevenboxRegistered: boolean
  clashRegistered: boolean
  supported: boolean
  needsSystemSettings?: boolean
  detail?: string
}
export interface RuntimeStatus {
  telemetryLastOkAt?: string
  systemProxyError?: string
  tunError?: string
  configWarnings?: { code:string; level:'warn'|'error'; title:string; detail:string; action?:string }[]
  activeMixedPort?: number
  activeCorePath?: string
  viaHelper?: boolean
  telemetryError?: string
  connected: boolean
  connecting: boolean
  coreInstalled: boolean
  corePath: string
  activeNodeId: string
  activeNodeName: string
  routingMode: RoutingMode
  systemProxyOn: boolean
  tunActive: boolean
  isAdmin: boolean
  helperInstalled: boolean
  helperRunning: boolean
  canUseTun: boolean
  healthStatus: 'idle' | 'healthy' | 'degraded' | 'rolled_back'
  lastError?: string
  uptimeSeconds: number
  uploadSpeed: number
  downloadSpeed: number
  uploadTotal: number
  downloadTotal: number
}

export interface ConnectionInfo {
  status?: 'active' | 'failed'
  source?: 'log' | 'snapshot'
  failReason?: string
  processName?: string
  processPath?: string
  appIcon?: string
  rulePayload?: string
  id: string
  host: string
  destination: string
  network: string
  rule: string
  chain: string
  upload: number
  download: number
  start: string
}

export interface LogEntry {
  time: string
  level: 'info' | 'warn' | 'error'
  source: string
  message: string
}

export interface EmergencyResult {
  success: boolean
  actions: string[]
  message: string
}

export interface RouteTestResult {
  domain: string
  action: 'direct' | 'proxy' | 'block' | 'unknown'
  reason: string
  serviceId?: string
  serviceName?: string
  nodeName?: string
}

export interface BuiltinDomainGroup {
  category: string
  domains: string[]
}

export interface UpdateInfo {
  currentVersion: string
  latestVersion: string
  hasUpdate: boolean
  releaseName: string
  releaseNotes: string
  releaseUrl: string
  publishedAt: string
  assetName: string
  downloadUrl: string
  assetSize: number
  sha256?: string
  checkedAt: string
}

export type UpdateStatus =
  | 'idle'
  | 'checking'
  | 'available'
  | 'up_to_date'
  | 'downloading'
  | 'verifying'
  | 'installing'
  | 'restarting'
  | 'error'

export interface UpdateProgress {
  status: UpdateStatus
  downloadedBytes: number
  totalBytes: number
  percent: number
  message: string
  error?: string
  info?: UpdateInfo
}
