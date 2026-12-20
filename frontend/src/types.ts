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
  network?: string
  tls: boolean
  sni?: string
  subscriptionId?: string
  groupName?: string
  pinned?: boolean
  latencyMs: number
  speedBps: number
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

export interface RoutingConfig {
  mode: RoutingMode
  ruleFinalAction?: 'proxy' | 'direct'
  bypassLan: boolean
  bypassCn: boolean
  blockAds: boolean
  customRules: RoutingRule[]
}

export interface AppSettings {
  mixedPort: number
  clashApiPort: number
  systemProxy: boolean
  tunEnabled: boolean
  tunStack: 'gvisor' | 'mixed' | 'system'
  tunStrictRoute: boolean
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
  groupName: string
  upload: number
  download: number
}

export interface DailyTrafficRecord {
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
}

export interface RuntimeStatus {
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
