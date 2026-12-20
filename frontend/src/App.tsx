import { useCallback, useEffect, useState } from 'react'
import { Activity, ArrowUpCircle, Gauge, Globe, Moon, Settings, Split, Sun } from 'lucide-react'
import type {
  AppSettings,
  AppState,
  ConnectionInfo,
  DailyTrafficRecord,
  DataDirInfo,
  LogEntry,
  ProxyTakeoverMode,
  RoutingConfig,
  RoutingMode,
  RuntimeStatus,
  UpdateProgress,
} from './types'
import { bridge, isWailsRuntime } from './lib/bridge'
import { DashboardView } from './components/DashboardView'
import { NodesView } from './components/NodesView'
import { RoutingView } from './components/RoutingView'
import { MonitorView } from './components/MonitorView'
import { SettingsView } from './components/SettingsView'

type NavTab = 'dashboard' | 'nodes' | 'routing' | 'monitor' | 'settings'

const NAV_ITEMS: { id: NavTab; label: string; icon: typeof Gauge }[] = [
  { id: 'dashboard', label: '一键总览', icon: Gauge },
  { id: 'nodes', label: '节点与订阅', icon: Globe },
  { id: 'routing', label: '可视化分流', icon: Split },
  { id: 'monitor', label: '实时诊断', icon: Activity },
  { id: 'settings', label: '安全与设置', icon: Settings },
]

const EMPTY_STATUS: RuntimeStatus = {
  connected: false,
  connecting: false,
  coreInstalled: false,
  corePath: '',
  activeNodeId: '',
  activeNodeName: '',
  routingMode: 'rule',
  systemProxyOn: false,
  tunActive: false,
  isAdmin: false,
  helperInstalled: false,
  helperRunning: false,
  canUseTun: false,
  healthStatus: 'idle',
  uptimeSeconds: 0,
  uploadSpeed: 0,
  downloadSpeed: 0,
  uploadTotal: 0,
  downloadTotal: 0,
}

export default function App() {
  const [tab, setTab] = useState<NavTab>('dashboard')
  const [state, setState] = useState<AppState | null>(null)
  const [status, setStatus] = useState<RuntimeStatus>(EMPTY_STATUS)
  const [connections, setConnections] = useState<ConnectionInfo[]>([])
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [trafficHistory, setTrafficHistory] = useState<DailyTrafficRecord[]>([])
  const [dataDirInfo, setDataDirInfo] = useState<DataDirInfo | null>(null)
  const [appVersion, setAppVersion] = useState<string>('v0.1.0')
  const [lanIp, setLanIp] = useState<string>('127.0.0.1')
  const [updateProgress, setUpdateProgress] = useState<UpdateProgress>({
    status: 'idle',
    downloadedBytes: 0,
    totalBytes: 0,
    percent: 0,
    message: '',
  })
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [downHistory, setDownHistory] = useState<number[]>(() => Array(24).fill(0))
  const [upHistory, setUpHistory] = useState<number[]>(() => Array(24).fill(0))
  const [busy, setBusy] = useState(false)
  const [testingMode, setTestingMode] = useState<'idle' | 'latency' | 'speed'>('idle')
  const [testingNodeId, setTestingNodeId] = useState<string | null>(null)
  const [toast, setToast] = useState<{ type: 'ok' | 'err'; text: string } | null>(null)

  const isLightTheme = state ? state.settings.theme !== 'dark' : true

  // Sync HTML root class and browser favicon with active theme (dark by default)
  useEffect(() => {
    const root = document.documentElement
    if (isLightTheme) {
      root.classList.remove('dark')
    } else {
      root.classList.add('dark')
    }
    const iconLink = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (iconLink) {
      iconLink.href = isLightTheme ? '/logo-light.png' : '/logo.png'
    }
  }, [isLightTheme])

  const notify = useCallback((type: 'ok' | 'err', text: string) => {
    setToast({ type, text })
    setTimeout(() => {
      setToast((prev) => (prev?.text === text ? null : prev))
    }, 3800)
  }, [])

  const refreshState = useCallback(async () => {
    const [s, dir, ver, upd, ip] = await Promise.all([
      bridge.getState(),
      bridge.getDataDirInfo(),
      bridge.getAppVersion(),
      bridge.getUpdateProgress(),
      bridge.getLocalLanIp(),
    ])
    setState(s)
    setTrafficHistory(s.trafficHistory ?? [])
    setDataDirInfo(dir)
    setAppVersion(ver)
    setUpdateProgress(upd)
    setLanIp(ip)
  }, [])

  const pollTelemetry = useCallback(async () => {
    const [st, upd] = await Promise.all([
      bridge.getRuntimeStatus(),
      bridge.getUpdateProgress(),
    ])
    setStatus(st)
    setUpdateProgress(upd)
    setDownHistory((prev) => [...prev.slice(1), st.downloadSpeed])
    setUpHistory((prev) => [...prev.slice(1), st.uploadSpeed])
    if (tab === 'dashboard') {
      const hist = await bridge.getTrafficHistory()
      setTrafficHistory(hist)
    }
    if (tab === 'monitor') {
      const [c, l] = await Promise.all([bridge.getConnections(), bridge.getLogs()])
      setConnections(c)
      setLogs(l)
    }
  }, [tab])

  useEffect(() => {
    void refreshState()
    void pollTelemetry()
  }, [refreshState, pollTelemetry])

  useEffect(() => {
    const timer = setInterval(() => {
      void pollTelemetry()
    }, 1000)
    return () => clearInterval(timer)
  }, [pollTelemetry])

  const handleToggleConnect = async () => {
    setBusy(true)
    try {
      if (status.connected) {
        await bridge.disconnect()
        notify('ok', '已断开代理并恢复直连网络')
      } else {
        await bridge.connect()
        notify('ok', '已开启代理，防断网自检通过')
      }
      await Promise.all([refreshState(), pollTelemetry()])
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const handleChangeMode = async (mode: RoutingMode) => {
    try {
      await bridge.setRoutingMode(mode)
      await refreshState()
      notify(
        'ok',
        `已切换为${mode === 'rule' ? '智能分流' : mode === 'global' ? '全局代理' : '仅直连'}模式`,
      )
    } catch (err) {
      notify('err', String(err))
    }
  }

  const handleChangeTakeoverMode = async (mode: ProxyTakeoverMode) => {
    setBusy(true)
    try {
      await bridge.setProxyTakeoverMode(mode)
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', mode === 'tun' ? '已切换为 TUN 全局接管模式' : '已切换为系统代理模式')
    } catch (err) {
      await Promise.all([refreshState(), pollTelemetry()])
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const handleInstallTunHelper = async () => {
    setBusy(true)
    try {
      await bridge.installTunHelper()
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', 'TUN 后台服务已就绪，使用内置内核时无需重启客户端')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const handleUninstallTunHelper = async () => {
    setBusy(true)
    try {
      await bridge.uninstallTunHelper()
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', '已卸载 TUN 后台护航服务')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const handleRelaunchAsAdmin = async () => {
    try {
      await bridge.relaunchAsAdmin()
      notify('ok', '正在以管理员权限重启 ElevenBox...')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleUpdateSettings = async (next: AppSettings) => {
    try {
      const prevTheme = state?.settings.theme
      await bridge.updateSettings(next)
      await refreshState()
      if (prevTheme && prevTheme !== next.theme) {
        notify('ok', next.theme === 'light' ? '已切换为白天（白色）主题' : '已切换为夜晚（暗色）主题')
      } else {
        notify('ok', '设置已更新')
      }
    } catch (err) {
      notify('err', String(err))
    }
  }

  const handleQuickToggleTheme = () => {
    if (!state) return
    const nextTheme = state.settings.theme === 'light' ? 'dark' : 'light'
    void handleUpdateSettings({ ...state.settings, theme: nextTheme })
  }

  const handleImport = async (name: string, content: string) => {
    try {
      const count = await bridge.importContent(name, content)
      await refreshState()
      notify('ok', `成功导入 ${count} 个节点`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleRefreshSub = async (subId: string) => {
    try {
      const count = await bridge.refreshSubscription(subId)
      await refreshState()
      notify('ok', `订阅已刷新，共更新 ${count} 个节点`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleRefreshAllSubs = async () => {
    try {
      const count = await bridge.refreshAllSubscriptions()
      await refreshState()
      notify('ok', `全部远程订阅已刷新，共更新 ${count} 个节点`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleUpdateSub = async (subId: string, newName: string, newUrl: string) => {
    const prevUrl = state?.subscriptions.find((s) => s.id === subId)?.url?.trim() ?? ''
    try {
      await bridge.updateSubscription(subId, newName, newUrl)
      await Promise.all([refreshState(), pollTelemetry()])
      const urlChanged = newUrl.trim() !== prevUrl
      notify(
        'ok',
        urlChanged
          ? `分组「${newName}」已保存，点击「刷新订阅」即可按新链接拉取节点`
          : `分组已更新为「${newName}」，节点与流量统计已同步`,
      )
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
      throw err
    }
  }

  const handleDeleteSub = async (subId: string) => {
    try {
      await bridge.deleteSubscription(subId)
      await refreshState()
      notify('ok', '已删除该分组及其节点')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleSelectNode = async (id: string) => {
    try {
      await bridge.selectNode(id)
      await refreshState()
      notify('ok', '已切换当前节点')
    } catch (err) {
      notify('err', String(err))
    }
  }

  const handleTogglePinNode = async (id: string) => {
    try {
      await bridge.togglePinNode(id)
      await refreshState()
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleDeleteNode = async (id: string) => {
    await bridge.deleteNode(id)
    await refreshState()
  }

  const handleTestLatencyGroup = async (subId: string) => {
    setTestingMode('latency')
    try {
      await bridge.testLatencyGroup(subId)
      await refreshState()
      notify('ok', subId === 'all' ? '全部节点极速延迟测速完成' : '当前分组延迟测速完成')
    } catch (err) {
      notify('err', String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleTestSpeedGroup = async (subId: string) => {
    setTestingMode('speed')
    try {
      await bridge.testSpeedGroup(subId)
      await refreshState()
      notify('ok', subId === 'all' ? '全部节点延迟与下载网速测试完成' : '当前分组延迟与网速测试完成')
    } catch (err) {
      notify('err', String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleTestSingle = async (id: string) => {
    setTestingNodeId(id)
    try {
      await bridge.testNode(id)
      await refreshState()
      notify('ok', '节点延迟与网速已更新')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setTestingNodeId(null)
    }
  }

  const handleSelectFastest = async () => {
    setTestingMode('speed')
    try {
      await bridge.selectFastestNode()
      await refreshState()
      notify('ok', '已根据延迟与真实网速自动优选最快节点')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleUpdateRouting = async (cfg: RoutingConfig) => {
    try {
      await bridge.updateRouting(cfg)
      await refreshState()
      notify('ok', '分流规则已保存并生效')
    } catch (err) {
      notify('err', String(err))
    }
  }

  const handleQuickAddRule = async (host: string, action: 'direct' | 'proxy' | 'block') => {
    try {
      await bridge.quickAddRule(host, action)
      await refreshState()
      const label = action === 'direct' ? '白名单（直连）' : action === 'proxy' ? '黑名单（代理）' : '屏蔽拦截'
      notify('ok', `已将 ${host} 加入${label}并生效`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleEmergencyRecover = async () => {
    const res = await bridge.emergencyNetworkRecover()
    await pollTelemetry()
    notify(res.success ? 'ok' : 'err', res.message)
  }

  const handleRefreshTrafficHistory = async () => {
    try {
      const [hist] = await Promise.all([bridge.getTrafficHistory(), pollTelemetry()])
      setTrafficHistory(hist)
      notify('ok', '流量统计数据已刷新')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleResetTrafficHistory = async () => {
    await bridge.resetTrafficHistory()
    setTrafficHistory([])
    notify('ok', '历史流量统计已清空')
  }

  const handleResetGroupTrafficHistory = async (groupId: string, groupName: string) => {
    try {
      await bridge.resetGroupTrafficHistory(groupId)
      const hist = await bridge.getTrafficHistory()
      setTrafficHistory(hist)
      notify('ok', `已清空分组「${groupName}」的流量统计`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleOpenDataDir = async () => {
    try {
      await bridge.openDataDir()
    } catch (err) {
      notify('err', String(err))
    }
  }

  const handleSwitchDataDir = async (newDir: string, migrateData: boolean) => {
    try {
      const res = await bridge.switchDataDir(newDir, migrateData)
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', res.message)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleResetDefaultDataDir = async (migrateData: boolean) => {
    try {
      const res = await bridge.resetDefaultDataDir(migrateData)
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', res.message)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleCheckForUpdate = async () => {
    setCheckingUpdate(true)
    try {
      const info = await bridge.checkForUpdate()
      const prog = await bridge.getUpdateProgress()
      setUpdateProgress(prog)
      if (info.hasUpdate) {
        notify('ok', `发现新版本 ${info.latestVersion}，可一键下载更新`)
      } else {
        notify('ok', `当前已是最新版本 (${info.currentVersion})`)
      }
    } catch (err) {
      const prog = await bridge.getUpdateProgress()
      setUpdateProgress(prog)
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setCheckingUpdate(false)
    }
  }

  const handleDownloadAndInstallUpdate = async () => {
    try {
      await bridge.downloadAndInstallUpdate()
      const prog = await bridge.getUpdateProgress()
      setUpdateProgress(prog)
      notify('ok', '开始从 GitHub 下载新版本，完成后将自动替换并重启')
    } catch (err) {
      const prog = await bridge.getUpdateProgress()
      setUpdateProgress(prog)
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleOpenReleasePage = async (url?: string) => {
    try {
      await bridge.openReleasePage(url || updateProgress.info?.releaseUrl || '')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  if (!state) {
    return (
      <div className="flex h-screen items-center justify-center bg-slate-50 text-sm text-slate-500 dark:bg-slate-950 dark:text-slate-400">
        正在加载 ElevenBox...
      </div>
    )
  }

  return (
    <div className="flex h-screen bg-slate-50 text-slate-900 transition-colors duration-200 dark:bg-slate-950 dark:text-slate-100">
      {/* Sidebar */}
      <aside className="flex w-56 shrink-0 flex-col border-r border-slate-200/90 bg-white px-3 py-5 transition-colors duration-200 dark:border-slate-800/80 dark:bg-slate-950">
        <div className="mb-6 flex items-center gap-3 px-2">
          <img
            src={isLightTheme ? '/logo-light.png' : '/logo.png'}
            alt="ElevenBox"
            className={`h-10 w-10 rounded-xl transition-all ${
              isLightTheme
                ? 'border border-slate-200/80 shadow-sm'
                : 'shadow-lg shadow-emerald-500/20'
            }`}
          />
          <div>
            <div className="flex items-center gap-1.5 text-base font-bold tracking-tight text-slate-900 dark:text-slate-100">
              ElevenBox
              <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-medium text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                {appVersion}
              </span>
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">
              {isWailsRuntime()
                ? status.helperRunning
                  ? '免提权 TUN · sing-box'
                  : status.isAdmin
                    ? '管理员模式 · sing-box'
                    : 'sing-box 原生版'
                : '前端交互预览版'}
            </div>
          </div>
        </div>

        <nav className="flex-1 space-y-1">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            const active = tab === item.id
            return (
              <button
                key={item.id}
                onClick={() => setTab(item.id)}
                className={`flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-all ${
                  active
                    ? 'bg-emerald-50 text-emerald-700 shadow-2xs dark:bg-slate-800/90 dark:text-emerald-300 dark:shadow-sm'
                    : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-900 dark:hover:text-slate-100'
                }`}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </button>
            )
          })}
        </nav>

        {/* Quick Update Banner + Theme Toggle + Connection Status Card */}
        <div className="mt-auto space-y-2.5">
          {updateProgress.info?.hasUpdate && (
            <button
              type="button"
              onClick={() => setTab('settings')}
              className="flex w-full items-center justify-between rounded-xl border border-emerald-500/40 bg-emerald-50/90 px-3 py-2 text-xs font-medium text-emerald-700 transition hover:bg-emerald-100/90 dark:border-emerald-500/35 dark:bg-emerald-500/15 dark:text-emerald-300 dark:hover:bg-emerald-500/25"
            >
              <span className="flex items-center gap-2 truncate">
                <ArrowUpCircle className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">新版本 {updateProgress.info.latestVersion}</span>
              </span>
              <span className="shrink-0 text-[11px] font-semibold">更新</span>
            </button>
          )}

          <button
            type="button"
            onClick={handleQuickToggleTheme}
            title="快速切换白天/夜晚主题"
            className="flex w-full items-center justify-between rounded-xl border border-slate-200 bg-slate-50/80 px-3 py-2 text-xs font-medium text-slate-700 transition hover:border-slate-300 hover:bg-slate-100 dark:border-slate-800/80 dark:bg-slate-900/50 dark:text-slate-300 dark:hover:border-slate-700 dark:hover:bg-slate-900"
          >
            <span className="flex items-center gap-2">
              {isLightTheme ? (
                <Sun className="h-3.5 w-3.5 text-amber-500" />
              ) : (
                <Moon className="h-3.5 w-3.5 text-indigo-400" />
              )}
              {isLightTheme ? '白天模式' : '夜晚模式'}
            </span>
            <span className="text-[11px] text-slate-400">切换</span>
          </button>

          <div className="rounded-xl border border-slate-200 bg-slate-50/80 p-3 text-xs dark:border-slate-800/80 dark:bg-slate-900/50">
            <div className="flex items-center justify-between">
              <span className="text-slate-500 dark:text-slate-400">连接状态</span>
              <span className="flex items-center gap-1.5 font-medium text-slate-800 dark:text-slate-100">
                <span
                  className={`h-2 w-2 rounded-full ${
                    status.connected
                      ? 'bg-emerald-500 shadow-[0_0_8px_#10b981] dark:bg-emerald-400'
                      : 'bg-slate-300 dark:bg-slate-600'
                  }`}
                />
                {status.connected ? '已连接' : '未连接'}
              </span>
            </div>
            <div className="mt-1.5 truncate text-[11px] text-slate-500">
              {status.activeNodeName || '尚未选择节点'}
            </div>
          </div>
        </div>
      </aside>

      {/* Main Content */}
      <main className="relative flex-1 overflow-y-auto px-7 py-6">
        <div className="mx-auto max-w-5xl">
          {tab === 'dashboard' && (
            <DashboardView
              state={state}
              status={status}
              trafficHistory={trafficHistory}
              downHistory={downHistory}
              upHistory={upHistory}
              busy={busy}
              onToggleConnect={handleToggleConnect}
              onChangeMode={handleChangeMode}
              onChangeTakeoverMode={handleChangeTakeoverMode}
              onInstallTunHelper={handleInstallTunHelper}
              onRelaunchAsAdmin={handleRelaunchAsAdmin}
              onSelectFastest={handleSelectFastest}
              onEmergencyRecover={handleEmergencyRecover}
              onRefreshHistory={handleRefreshTrafficHistory}
              onResetTrafficHistory={handleResetTrafficHistory}
              onResetGroupTrafficHistory={handleResetGroupTrafficHistory}
              onGoNodes={() => setTab('nodes')}
            />
          )}
          {tab === 'nodes' && (
            <NodesView
              nodes={state.nodes}
              subscriptions={state.subscriptions}
              selectedNodeId={state.selectedNodeId}
              testingMode={testingMode}
              testingNodeId={testingNodeId}
              onImport={handleImport}
              onRefreshSub={handleRefreshSub}
              onRefreshAllSubs={handleRefreshAllSubs}
              onUpdateSub={handleUpdateSub}
              onDeleteSub={handleDeleteSub}
              onSelect={handleSelectNode}
              onTogglePin={handleTogglePinNode}
              onDelete={handleDeleteNode}
              onTestLatencyGroup={handleTestLatencyGroup}
              onTestSpeedGroup={handleTestSpeedGroup}
              onTestSingle={handleTestSingle}
              onSelectFastest={handleSelectFastest}
            />
          )}
          {tab === 'routing' && (
            <RoutingView
              routing={state.routing}
              tunEnabled={state.settings.tunEnabled}
              onUpdateRouting={handleUpdateRouting}
              onChangeMode={handleChangeMode}
              onTestDomain={(input) => bridge.testDomainRoute(input)}
              onPreviewConfig={() => bridge.exportSingBoxPreview()}
              onLoadBuiltinCNDomains={() => bridge.getBuiltinCNDomainGroups()}
              onListProcesses={() => bridge.listRunningProcesses()}
            />
          )}
          {tab === 'monitor' && (
            <MonitorView
              connections={connections}
              logs={logs}
              onQuickAddRule={handleQuickAddRule}
            />
          )}
          {tab === 'settings' && (
            <SettingsView
              settings={state.settings}
              status={status}
              dataDirInfo={dataDirInfo}
              appVersion={appVersion}
              lanIp={lanIp}
              updateProgress={updateProgress}
              checkingUpdate={checkingUpdate}
              onUpdateSettings={handleUpdateSettings}
              onInstallTunHelper={handleInstallTunHelper}
              onUninstallTunHelper={handleUninstallTunHelper}
              onRelaunchAsAdmin={handleRelaunchAsAdmin}
              onEmergencyRecover={handleEmergencyRecover}
              onOpenDataDir={handleOpenDataDir}
              onBrowseDataDir={() => bridge.browseDataDir()}
              onSwitchDataDir={handleSwitchDataDir}
              onResetDefaultDataDir={handleResetDefaultDataDir}
              onCheckForUpdate={handleCheckForUpdate}
              onDownloadAndInstallUpdate={handleDownloadAndInstallUpdate}
              onOpenReleasePage={handleOpenReleasePage}
            />
          )}
        </div>

        {/* Floating Toast */}
        {toast && (
          <div
            className={`fixed bottom-5 right-5 z-50 rounded-xl border px-4 py-2.5 text-sm font-medium shadow-xl backdrop-blur-md ${
              toast.type === 'ok'
                ? 'border-emerald-200 bg-white/95 text-emerald-700 dark:border-emerald-500/40 dark:bg-slate-900/95 dark:text-emerald-300'
                : 'border-rose-200 bg-white/95 text-rose-600 dark:border-rose-500/40 dark:bg-slate-900/95 dark:text-rose-300'
            }`}
          >
            {toast.text}
          </div>
        )}
      </main>
    </div>
  )
}
