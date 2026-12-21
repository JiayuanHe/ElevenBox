import { useEscape, useForeground } from './lib/desktop'
import { useCallback, useEffect, useRef, useState } from 'react'
import { displayError, serialQueue } from './lib/safety'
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
import { bridge, isWailsRuntime, getWailsApp } from './lib/bridge'
import { DashboardView } from './components/DashboardView'
import { NodesView } from './components/NodesView'
import { RoutingView } from './components/RoutingView'
import { MonitorView } from './components/MonitorView'
import { DesktopSettings, ExitCard, PendingImport, useSpeedProgress } from './components/DesktopFeatures'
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
  const [appVersion, setAppVersion] = useState('未知')
  const [lanIp, setLanIp] = useState('')
  const [loadError, setLoadError] = useState('')
  const [statusError, setStatusError] = useState('正在读取运行状态')
  const [monitorError, setMonitorError] = useState('')
  const [directoryNotice, setDirectoryNotice] = useState('')
  const [refreshFailures, setRefreshFailures] = useState<string[]>([])
  const [write] = useState(serialQueue)
  const [sample] = useState(serialQueue)
  const stateRevision = useRef(0)
  const version = useRef(0)
  const serviceBusy = useRef(false)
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
    if (type === 'err') text = displayError(text)
    setToast({ type, text })
    setTimeout(() => {
      setToast((prev) => (prev?.text === text ? null : prev))
    }, 3800)
  }, [])

  const refreshState = useCallback(async () => {
    const revision = ++stateRevision.current
    try {
      const next = await bridge.getState()
      if (revision !== stateRevision.current) return
      setState(next)
      setLoadError('')
    } catch (err) {
      if (revision === stateRevision.current) setLoadError(displayError(err) || '读取配置失败')
    }
  }, [])

  const foreground = useForeground()
  useEscape()
  useEffect(() => {
    document.documentElement.dataset.accent = state?.settings.accentColor || 'emerald'
    document.documentElement.dataset.motion = state?.settings.reducedMotion || 'system'
  }, [state?.settings.accentColor, state?.settings.reducedMotion])
  const speed = useSpeedProgress(refreshState, testingMode !== 'idle', foreground)
  const [showLogs, setShowLogs] = useState(false)
  const refreshMetadata = useCallback(async () => {
    const revision = ++version.current
    const [dir, ver, ip] = await Promise.all([
      bridge.getDataDirInfo().catch(() => null),
      bridge.getAppVersion().catch(() => '未知'),
      bridge.getLocalLanIp().catch(() => ''),
    ])
    if (revision !== version.current) return
    setDataDirInfo(dir)
    setAppVersion(ver)
    setLanIp(ip)
  }, [])

  const pollTelemetry = useCallback(() => sample(async () => {
    // A user action must get a new sample, even when a timer request is in flight.
    let current: RuntimeStatus | undefined
    try {
      current = await bridge.getRuntimeStatus()
      setStatus(current)
      setStatusError('')
      const { downloadSpeed, uploadSpeed } = current
      setDownHistory(prev => [...prev.slice(1), downloadSpeed])
      setUpHistory(prev => [...prev.slice(1), uploadSpeed])
    } catch (err) {
      setStatusError('运行状态未知，' + displayError(err))
    }
    try {
      setUpdateProgress(await bridge.getUpdateProgress())
    } catch {
      setUpdateProgress(prev => ({ ...prev, status: 'error', error: '无法读取更新进度' }))
    }
    try {
      if (tab === 'dashboard') setTrafficHistory(await bridge.getTrafficHistory())
      if (tab === 'monitor') {
        const [connections, logs] = await Promise.all([bridge.getConnections(), bridge.getLogs()])
        setConnections(connections)
        setLogs(logs)
        setMonitorError(current?.telemetryError || '')
      }
    } catch (err) {
      if (tab === 'monitor') setMonitorError(displayError(err))
      else notify('err', '无法刷新流量统计')
    }
    return current
  }), [tab, sample, notify])

  useEffect(() => {
    if (!foreground) return
    void refreshMetadata()
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    let round = 0
    const tick = async () => {
      if (stopped) return
      // Periodic snapshots also pick up automatic failover and subscription refreshes.
      await Promise.all([pollTelemetry(), round++ % 2 === 0 && refreshState()])
      if (!stopped) timer = setTimeout(tick, 1000)
    }
    void tick()
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [refreshMetadata, refreshState, pollTelemetry, foreground])

  useEffect(() => window.runtime?.EventsOn<{result?: string; error?: string}>('hotkey:triggered', e => {
    notify(e.error ? 'err' : 'ok', e.error || e.result || '快捷键已触发')
    if (foreground) void Promise.all([refreshState(), pollTelemetry()])
  }), [foreground, notify, refreshState, pollTelemetry])

  const handleToggleConnect = async () => {
    setBusy(true)
    try {
      if (status.connected) {
        await bridge.disconnect()
        notify('ok', '已停止代理内核，请确认系统网络状态')
      } else {
        await bridge.connect()
        notify('ok', '连接操作已完成，请查看当前接管与自检状态')
      }
      await Promise.all([refreshState(), pollTelemetry()])
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const handleChangeMode = (mode: RoutingMode) => write(async () => {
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
  })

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

  const runServiceAction = async (action: () => Promise<void>, success: string) => {
    if (busy || serviceBusy.current) return
    if (status.connected && !window.confirm('操作可能先断开当前连接，取消系统授权也可能需要手动重连。确定继续？')) return
    serviceBusy.current = true
    setBusy(true)
    try {
      await action()
      notify('ok', success)
    } catch (err) {
      notify('err', displayError(err))
    } finally {
      await Promise.all([refreshState(), pollTelemetry()])
      serviceBusy.current = false
      setBusy(false)
    }
  }

  const handleInstallTunHelper = () => runServiceAction(bridge.installTunHelper, 'TUN 后台服务已就绪')
  const handleUninstallTunHelper = () => runServiceAction(bridge.uninstallTunHelper, '已卸载 TUN 后台服务')
  const handleRelaunchAsAdmin = () => runServiceAction(bridge.relaunchAsAdmin, '正在以管理员权限重启 ElevenBox…')

  const handleUpdateSettings = (patch: Partial<AppSettings>) => write(async () => {
    try {
      const latest = await bridge.getState()
      await bridge.updateSettings({ ...latest.settings, ...patch })
      notify('ok', '设置已更新')
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    } finally {
      await refreshState()
    }
  })

  const handleQuickToggleTheme = () => {
    if (!state) return
    const nextTheme = state.settings.theme === 'light' ? 'dark' : 'light'
    void handleUpdateSettings({ theme: nextTheme })
  }

  const handleImport = async (name: string, content: string) => {
    try {
      const count = await bridge.importContent(name, content)
      await refreshState()
      notify('ok', `成功导入 ${count} 个节点`)
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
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
    setRefreshFailures([])
    try {
      const snapshot = await bridge.getState()
      if (!snapshot.subscriptions.some(sub => sub.url?.trim())) {
        await refreshState()
        notify('ok', '当前没有可刷新的远程订阅链接')
        return
      }
      const { count, failures } = await bridge.refreshAllSubscriptions()
      // This desktop version also uses the empty-list message for a zero-node result.
      const diagnostics = failures?.filter(message => message.trim() !== '当前没有可刷新的远程订阅链接')
      setRefreshFailures(diagnostics?.map(displayError) ?? [])
      await refreshState()
      if (diagnostics?.length) notify('err', `更新了 ${count} 个节点，请查看刷新诊断`)
      else if (!failures) notify('ok', `更新了 ${count} 个节点，各组结果请查看诊断日志`)
      else if (count === 0) notify('ok', '本次未更新节点，各组结果请查看诊断日志')
      else notify('ok', `更新了 ${count} 个节点`)
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleUpdateSub = async (subId: string, newName: string, newUrl: string) => {
    const prevUrl = state?.subscriptions.find((s) => s.id === subId)?.url?.trim() ?? ''
    try {
      if (newUrl && state?.subscriptions.some(s => s.id !== subId &&
          s.url?.trim().toLowerCase() === newUrl.toLowerCase())) {
        throw new Error('该订阅链接已用于其他分组')
      }
      await bridge.updateSubscription(subId, newName, newUrl)
      await Promise.all([refreshState(), pollTelemetry()])
      const urlChanged = newUrl.trim() !== prevUrl
      notify(
        'ok',
        urlChanged
          ? newUrl ? `分组「${newName}」已保存，刷新订阅可拉取新节点` : '已改为本地分组'
          : `分组已更新为「${newName}」，节点与流量统计已同步`,
      )
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
      throw err
    }
  }

  const handleDeleteSub = async (subId: string) => {
    if (!window.confirm('确定删除整组节点？此操作无法撤销。')) return false
    try {
      await checkActiveNode(node => node.subscriptionId === subId)
      await bridge.deleteSubscription(subId)
      await refreshState()
      notify('ok', '已删除该分组及其节点')
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    }
  }

  const handleSelectNode = async (id: string) => {
    try {
      await bridge.selectNode(id)
      await Promise.all([refreshState(), pollTelemetry()])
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

  const checkActiveNode = async (matches: (node: AppState['nodes'][number]) => boolean) => {
    const [snapshot, runtime] = await Promise.all([bridge.getState(), bridge.getRuntimeStatus()])
    if (runtime.connecting || (runtime.connected &&
        snapshot.nodes.some(node => node.id === runtime.activeNodeId && matches(node)))) {
      throw new Error('请先断开代理或切换到其他节点，再删除正在使用的节点')
    }
  }

  const handleDeleteNode = async (id: string) => {
    if (!window.confirm('确定删除此节点？此操作无法撤销。')) return
    try {
      await checkActiveNode(node => node.id === id)
      await bridge.deleteNode(id)
      await refreshState()
    } catch (err) {
      notify('err', displayError(err))
    }
  }

  const testing = !!speed.task?.running || testingMode !== 'idle' || testingNodeId !== null

  const handleTestLatencyGroup = async (subId: string) => {
    if (testing) return
    setTestingMode('latency')
    try {
      await bridge.testLatencyGroup(subId)
      await refreshState()
      if ((await getWailsApp()?.GetSpeedTestState?.())?.cancelled) { notify('ok', '已取消测速，已完成结果已保留'); return }
      notify('ok', subId === 'all' ? '全部节点极速延迟测速完成' : '当前分组延迟测速完成')
    } catch (err) {
      notify('err', String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleTestSpeedGroup = async (subId: string) => {
    if (testing) return
    setTestingMode('speed')
    try {
      await bridge.testSpeedGroup(subId)
      await refreshState()
      if ((await getWailsApp()?.GetSpeedTestState?.())?.cancelled) { notify('ok', '已取消测速，已完成结果已保留'); return }
      notify('ok', subId === 'all' ? '全部节点延迟与下载网速测试完成' : '当前分组延迟与网速测试完成')
    } catch (err) {
      notify('err', String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleTestSingle = async (id: string) => {
    if (testing) return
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
    if (testing || !state?.nodes.length) return
    const latencyOnly = state.nodes.length > 6
    setTestingMode(latencyOnly ? 'latency' : 'speed')
    try {
      await bridge.selectFastestNode()
      await refreshState()
      notify('ok', latencyOnly ? '已按全局延迟测试结果优选节点' : '已完成全局节点优选')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setTestingMode('idle')
    }
  }

  const handleUpdateRouting = (mutate: (cfg: RoutingConfig) => RoutingConfig) => write(async () => {
    try {
      const latest = await bridge.getState()
      await bridge.updateRouting(mutate(latest.routing))
      notify('ok', '分流配置已保存，仅直连模式下自定义规则暂停')
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    } finally {
      await refreshState()
    }
  })

  const handleQuickAddRule = async (host: string, action: 'direct' | 'proxy' | 'block') => {
    try {
      await write(() => bridge.quickAddRule(host, action))
      await refreshState()
      const label = action === 'direct' ? '白名单（直连）' : action === 'proxy' ? '黑名单（代理）' : '屏蔽拦截'
      notify('ok', `已将 ${host} 加入${label}` + (status.routingMode === 'direct' ? '，请切回智能分流后使用' : ''))
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleEmergencyRecover = async () => {
    try {
      const res = await bridge.emergencyNetworkRecover()
      notify(res.success ? 'ok' : 'err', res.message)
    } catch (err) {
      notify('err', displayError(err))
    } finally {
      await pollTelemetry()
    }
  }

  const handleRefreshTrafficHistory = async () => {
    try {
      const hist = await bridge.getTrafficHistory()
      setTrafficHistory(hist)
      notify('ok', '流量统计数据已刷新')
    } catch (err) {
      notify('err', err instanceof Error ? err.message : String(err))
    }
  }

  const handleResetTrafficHistory = async () => {
    try {
      await bridge.resetTrafficHistory()
      setTrafficHistory([])
      notify('ok', '历史流量统计已清空')
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    }
  }

  const handleResetGroupTrafficHistory = async (groupId: string, groupName: string) => {
    try {
      await bridge.resetGroupTrafficHistory(groupId)
      const hist = await bridge.getTrafficHistory()
      setTrafficHistory(hist)
      notify('ok', `已清空分组「${groupName}」的流量统计`)
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    }
  }

  const handleOpenDataDir = async () => {
    try {
      await bridge.openDataDir()
    } catch (err) {
      notify('err', String(err))
    }
  }

  const changeDirectory = (path: string | null, migrate: boolean) => write(async () => {
    setDirectoryNotice('')
    try {
      const result = path === null
        ? await bridge.resetDefaultDataDir(migrate)
        : await bridge.switchDataDir(path, migrate)
      if (!result.success) throw new Error(result.message || '未能切换数据目录')
      // A committed directory switch can carry a reconnect warning. Keep it visible.
      setDirectoryNotice(result.message || '目录已切换，请查看连接状态')
      return true
    } catch (err) {
      notify('err', displayError(err))
      return false
    } finally {
      await Promise.all([refreshState(), refreshMetadata(), pollTelemetry()])
    }
  })

  const handleCheckForUpdate = async () => {
    setCheckingUpdate(true)
    try {
      const info = await bridge.checkForUpdate()
      const prog = await bridge.getUpdateProgress()
      setUpdateProgress(prog)
      if (info.hasUpdate) {
        notify('ok', `发现新版本 ${info.latestVersion}，请查看可用更新方式`)
      } else {
        notify('ok', `当前已是最新版本 (${info.currentVersion})`)
      }
    } catch (err) {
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
      notify('ok', '已提交更新请求，请查看下载和安装进度')
    } catch (err) {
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
        {loadError ? (
          <div role="alert">无法加载配置：{loadError}
            <button className="ml-3 underline" onClick={() => void refreshState()}>重试</button>
          </div>
        ) : '正在加载 ElevenBox...'}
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
                onClick={() => { setShowLogs(false); setTab(item.id) }}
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
                    !statusError && status.connected
                      ? 'bg-emerald-500 shadow-[0_0_8px_var(--eb-accent)] dark:bg-emerald-400'
                      : 'bg-slate-300 dark:bg-slate-600'
                  }`}
                />
                  {statusError ? '未知' : status.connecting ? '连接中' : status.connected ? '已连接' : '未连接'}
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
          {tab !== 'dashboard' && <h1 key={tab} className="eb-title">{NAV_ITEMS.find(item => item.id === tab)?.label}</h1>}
          {(loadError || statusError || status.lastError) && (
            <div role="alert" className="mb-3 break-all rounded-lg bg-amber-100 p-3 text-xs text-amber-900">
              {[loadError, statusError, status.lastError].filter(Boolean).map(displayError).join(' · ')}
            </div>
          )}
          <PendingImport refresh={refreshState} />
          {tab === 'dashboard' && !statusError && status.configWarnings?.map(w => (
            <div role="alert" key={w.code} className={'mb-3 flex flex-wrap items-center gap-3 rounded-xl p-3 text-xs ' + (w.level === 'error' ? 'bg-rose-100 text-rose-900' : 'bg-amber-100 text-amber-900')}>
              <strong>{w.title}</strong>{displayError(w.detail)}
              {w.action === 'retry_takeover' && <>
                <button disabled={busy} onClick={() => void runServiceAction(async () => {
                  await bridge.setProxyTakeoverMode('system')
                  if (!status.connected) await bridge.connect()
                }, '已重新申请系统代理')}>一键重试</button>
                <button disabled={busy} onClick={() => void handleEmergencyRecover()}>网络急救</button>
              </>}
              {w.action === 'switch_system_proxy' && <>
                <button disabled={busy} onClick={() => void handleInstallTunHelper()}>重新授权</button>
                <button disabled={busy} onClick={() => void handleChangeTakeoverMode('system')}>降级为系统代理</button>
              </>}
              {w.action === 'open_logs' && <button onClick={() => { setShowLogs(true); setTab('monitor') }}>查看日志</button>}
            </div>
          ))}
          {tab === 'dashboard' && (
            <DashboardView
              state={state}
              status={status}
              trafficHistory={trafficHistory}
              downHistory={downHistory}
              upHistory={upHistory}
              busy={busy}
              statusUnknown={!!statusError}
              testing={testing}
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
          <ExitCard status={statusError || (status.connected && status.activeNodeId !== state.selectedNodeId) ? EMPTY_STATUS : status} auto={state.settings.autoProbeExitInfo !== false} visible={tab === 'dashboard'} />
          {(tab === 'nodes' || tab === 'dashboard') && (speed.task?.running || (testingMode !== 'idle' && getWailsApp()?.CancelSpeedTest)) && <div className="mb-4 flex items-center gap-3 rounded-xl border border-emerald-500/30 p-3 text-sm">
            {speed.task?.running ? '测速中 ' + speed.task.completed + ' / ' + speed.task.total : '正在启动测速…'}
            <progress className="flex-1 accent-emerald-600" value={speed.task?.running ? speed.task.completed : undefined} max={speed.task?.total || 1} />
            <button disabled={speed.cancelling} onClick={() => void speed.cancel()}>{speed.cancelling ? '取消中…' : '取消'}</button>
          </div>}
          {speed.error && <div role="alert">{speed.error}</div>}
          {tab === 'nodes' && (
            <NodesView
              refreshFailures={refreshFailures}
              nodes={state.nodes.map(n => speed.metrics[n.id] ? { ...n, ...speed.metrics[n.id] } : n)}
              subscriptions={state.subscriptions}
              selectedNodeId={state.selectedNodeId}
              testingMode={speed.task?.running ? speed.task.kind : testingMode}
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
              connected={status.connected}
              initialLogs={showLogs}
              retry={pollTelemetry}
              lastOK={status.telemetryLastOkAt}
              error={statusError || monitorError}
              connections={connections}
              logs={logs}
              onQuickAddRule={handleQuickAddRule}
            />
          )}
          {tab === 'settings' && <DesktopSettings auto={state.settings.autoProbeExitInfo !== false} update={on => void handleUpdateSettings({autoProbeExitInfo:on})} refresh={refreshState} />}
          {tab === 'settings' && (
            <SettingsView
              restore={(path, mode) => write(async () => {
                const app = getWailsApp()
                if (!app?.RestoreBackup) throw Error()
                const result = await app.RestoreBackup(path, mode)
                if (result.success) await Promise.all([refreshState(), pollTelemetry()])
                return result
              })}
              busy={busy || !!statusError}
              directoryNotice={directoryNotice}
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
              onSwitchDataDir={changeDirectory}
              onResetDefaultDataDir={migrate => changeDirectory(null, migrate)}
              onCheckForUpdate={handleCheckForUpdate}
              onDownloadAndInstallUpdate={handleDownloadAndInstallUpdate}
              onOpenReleasePage={handleOpenReleasePage}
            />
          )}
        </div>

        {/* Floating Toast */}
        {toast && (
          <div
            role="status"
            className={`fixed bottom-5 right-5 z-[100] max-w-lg break-all rounded-xl border px-4 py-2.5 text-sm font-medium shadow-xl backdrop-blur-md ${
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
