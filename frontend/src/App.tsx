import { useEscape, useForeground } from './lib/desktop'
import { useCallback, useEffect, useRef, useState } from 'react'
import { displayError, serialQueue } from './lib/safety'
import { Sidebar, NAV_ITEMS, type NavTab } from './components/Sidebar'
import {
  normalizeAccentColor,
  type AppSettings,
  type AppState,
  type ConnectionInfo,
  type DailyTrafficRecord,
  type DataDirInfo,
  type LogEntry,
  type NodeOverridePatch,
  type NodeOverrideResult,
  type ProxyTakeoverMode,
  type RoutingConfig,
  type RoutingMode,
  type RuntimeStatus,
  type ServicePreset,
  type UpdateProgress,
} from './types'
import { bridge, getWailsApp } from './lib/bridge'
import { pickBestNodeId } from './lib/format'
import { DashboardView } from './components/DashboardView'
import { useActionConfirm } from './components/ActionConfirm'
import { NodesView } from './components/NodesView'
import { RoutingView } from './components/RoutingView'
import { MonitorView } from './components/MonitorView'
import { PendingImport, useSpeedProgress } from './components/DesktopFeatures'
import { SettingsView } from './components/SettingsView'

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

// Keep surviving connections in place even when the core changes enumeration order.
// Only rows from the new snapshot survive, with fresh counters and metadata.
function updateConnections(previous: ConnectionInfo[] | undefined, incoming: ConnectionInfo[]) {
  if (!previous?.length || !incoming.length) return incoming
  const pending = new Map(incoming.map(row => [row.id, row]))
  const rows: ConnectionInfo[] = []
  for (const old of previous) {
    const current = pending.get(old.id)
    if (current) {
      rows.push(current)
      pending.delete(old.id)
    }
  }
  return rows.concat([...pending.values()])
}

export default function App() {
  const [tab, setTab] = useState<NavTab>(() => {
    if (typeof window !== 'undefined' && new URLSearchParams(window.location.search).get('ebTab') === 'routing') {
      return 'routing'
    }
    return 'dashboard'
  })
  const [state, setState] = useState<AppState | null>(null)
  const [status, setStatus] = useState<RuntimeStatus>(EMPTY_STATUS)
  const [connections, setConnections] = useState<ConnectionInfo[]>()
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [trafficHistory, setTrafficHistory] = useState<DailyTrafficRecord[]>([])
  const [dataDirInfo, setDataDirInfo] = useState<DataDirInfo | null>(null)
  const [appVersion, setAppVersion] = useState('未知')
  const [lanIp, setLanIp] = useState('')
  const [loadError, setLoadError] = useState('')
  const [statusError, setStatusError] = useState('正在读取运行状态')
  const [monitorError, setMonitorError] = useState('')
  const [logError, setLogError] = useState('')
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
  const { ask, confirmation } = useActionConfirm()
  useEffect(() => {
    document.documentElement.dataset.accent = normalizeAccentColor(state?.settings.accentColor)
    document.documentElement.dataset.motion = state?.settings.reducedMotion || 'system'
  }, [state?.settings.accentColor, state?.settings.reducedMotion])
  const speed = useSpeedProgress(refreshState, testingMode !== 'idle', foreground)
  const [showLogs, setShowLogs] = useState(false)
  const [servicePresets, setServicePresets] = useState<ServicePreset[]>([])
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
      if (!current.connected) {
        setConnections(undefined)
        setMonitorError('')
      }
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
    if (tab === 'dashboard') {
      try {
        setTrafficHistory(await bridge.getTrafficHistory())
      } catch {
        notify('err', '无法刷新流量统计')
      }
    }
    if (tab === 'monitor') {
      const [rows, logs] = await Promise.allSettled([bridge.getConnections(), bridge.getLogs()])
      if (current?.connected) {
        if (rows.status === 'fulfilled') {
          const snapshot = rows.value
          // Sample() keeps the previous good snapshot on a transient Clash API error.
          if (!current.telemetryError || snapshot.length) {
            setConnections(previous => updateConnections(previous, snapshot))
          }
          setMonitorError('')
        } else setMonitorError(displayError(rows.reason))
      }
      if (logs.status === 'fulfilled') {
        setLogs(logs.value)
        setLogError('')
      } else setLogError(displayError(logs.reason))
    }
    return current
  }), [tab, sample, notify])

  useEffect(() => {
    void bridge.getBuiltinServicePresets().then(setServicePresets).catch(() => setServicePresets([]))
  }, [])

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

  // Clear button focus on mouse clicks (detail > 0) so Win32 theme/focus changes never
  // promote a clicked button to :focus-visible, while keeping keyboard Tab navigation intact.
  useEffect(() => {
    const onPointerClick = (e: MouseEvent) => {
      if (e.detail <= 0 || !(e.target instanceof Element)) return
      const btn = e.target.closest('button')
      if (btn instanceof HTMLElement) btn.blur()
    }
    window.addEventListener('click', onPointerClick)
    return () => window.removeEventListener('click', onPointerClick)
  }, [])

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
      const [, runtime] = await Promise.all([refreshState(), pollTelemetry()])
      if (mode === 'tun') {
        if (!runtime) return notify('err', '无法确认 TUN 状态，请查看实时诊断')
        if (runtime.tunActive) notify('ok', 'TUN 已接管流量')
        else if (!runtime.connected) notify('ok', '已选择 TUN 模式，连接后生效')
        else notify('err', runtime.tunError || 'TUN 尚未接管流量，请重新连接')
      } else notify('ok', '已切换为系统代理模式')
    } catch (err) {
      await Promise.all([refreshState(), pollTelemetry()])
      notify('err', err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const runServiceAction = async (action: () => Promise<void>, success: string) => {
    if (busy || serviceBusy.current) return
    const uninstall = action === bridge.uninstallTunHelper
    if (uninstall || status.connected || action === bridge.installTunHelper) {
      const warning = status.connected ? '操作可能先断开当前连接，取消系统授权后也可能需要手动重连。' : ''
      if (!await ask({
        title: uninstall ? '卸载后台免密授权服务？' : '需要系统授权',
        message: warning + (uninstall ? '卸载后系统代理与 TUN 可能需要重新授权。' : '继续后将请求系统授权。'),
        action: uninstall ? '确认卸载' : '继续授权',
        danger: uninstall,
      })) return
    }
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

  const handleInstallTunHelper = () => runServiceAction(bridge.installTunHelper, '后台免密授权服务已就绪')
  const handleUninstallTunHelper = async () => {
    await runServiceAction(bridge.uninstallTunHelper, '已卸载后台免密授权服务')
  }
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
      const result = await bridge.refreshSubscriptionDetailed(subId)
      await refreshState()
      if (result.unmatchedOverrideCount > 0) {
        notify('ok', `订阅已刷新，共更新 ${result.count} 个节点；${result.unmatchedOverrideCount} 条自定义修改暂未匹配新节点，已保留`)
      } else {
        notify('ok', `订阅已刷新，共更新 ${result.count} 个节点`)
      }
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
      const { count, failures, unmatchedOverrideCount } = await bridge.refreshAllSubscriptions()
      // This desktop version also uses the empty-list message for a zero-node result.
      const diagnostics = failures?.filter(message => message.trim() !== '当前没有可刷新的远程订阅链接')
      setRefreshFailures(diagnostics?.map(displayError) ?? [])
      await refreshState()
      if (diagnostics?.length) notify('err', `更新了 ${count} 个节点，请查看刷新诊断`)
      else if (!failures) notify('ok', `更新了 ${count} 个节点，各组结果请查看诊断日志`)
      else if ((unmatchedOverrideCount ?? 0) > 0) notify('ok', `更新了 ${count} 个节点；${unmatchedOverrideCount} 条自定义修改暂未匹配新节点，已保留`)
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
    const group = state?.subscriptions.find(sub => sub.id === subId)
    const count = state?.nodes.filter(node => node.subscriptionId === subId).length ?? 0
    if (!await ask({
      title: '删除分组？', action: '确认删除', danger: true,
      message: `将删除分组「${group?.name || '未命名'}」及其中的 ${count} 个节点。此操作无法撤销。`,
    })) return false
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
    const node = state?.nodes.find(item => item.id === id)
    if (!await ask({
      title: '删除节点？', action: '确认删除', danger: true,
      message: `将删除节点「${node?.name || '未命名'}」。此操作无法撤销。`,
    })) return
    try {
      await checkActiveNode(node => node.id === id)
      await bridge.deleteNode(id)
      await refreshState()
      notify('ok', '已删除该节点')
    } catch (err) {
      notify('err', displayError(err))
    }
  }

  const handleUpdateNodeOverride = async (id: string, patch: NodeOverridePatch): Promise<NodeOverrideResult> => {
    try {
      const result = await bridge.updateNodeOverride(id, patch)
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', result.reconnected ? '节点配置已保存并已重连生效' : '节点配置已保存')
      return result
    } catch (err) {
      notify('err', displayError(err))
      throw err
    }
  }

  const handleResetNodeOverride = async (id: string): Promise<NodeOverrideResult> => {
    try {
      const result = await bridge.resetNodeOverride(id)
      await Promise.all([refreshState(), pollTelemetry()])
      notify('ok', result.reconnected ? '已恢复订阅原值并已重连生效' : '已恢复订阅原值')
      return result
    } catch (err) {
      notify('err', displayError(err))
      throw err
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

  const handleSelectFastest = async (groupId = 'all') => {
    if (testing || !state?.nodes.length) return
    const scoped =
      groupId === 'all' ? state.nodes : state.nodes.filter((node) => node.subscriptionId === groupId)
    if (!scoped.length) return
    const latencyOnly = scoped.length > 6
    setTestingMode(latencyOnly ? 'latency' : 'speed')
    try {
      if (groupId === 'all') {
        await bridge.selectFastestNode()
        await refreshState()
        notify('ok', latencyOnly ? '已按全局延迟测试结果优选节点' : '已完成全局节点优选')
        return
      }
      const tested = latencyOnly
        ? await bridge.testLatencyGroup(groupId)
        : await bridge.testSpeedGroup(groupId)
      if ((await getWailsApp()?.GetSpeedTestState?.())?.cancelled) {
        notify('ok', '已取消测速，已完成结果已保留')
        return
      }
      const candidates = tested.filter((node) => node.subscriptionId === groupId)
      const bestID = pickBestNodeId(candidates)
      if (!bestID) throw new Error('当前分组没有可连通的节点')
      await bridge.selectNode(bestID)
      await refreshState()
      notify('ok', latencyOnly ? '已按当前分组延迟测试结果优选节点' : '已完成当前分组节点优选')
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

  const handleSetServiceRouteNode = (serviceId: string, nodeId: string) => write(async () => {
    try {
      await bridge.setServiceRouteNode(serviceId, nodeId)
      notify('ok', '专属线路出口已更新')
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
      <div
        className="flex h-screen items-center justify-center text-sm"
        style={{ background: 'var(--eb-shell)', color: 'var(--eb-ink-sub)' }}
      >
        {loadError ? (
          <div role="alert">
            无法加载配置：{loadError}
            <button className="ml-3 underline" onClick={() => void refreshState()}>
              重试
            </button>
          </div>
        ) : (
          '正在加载 ElevenBox...'
        )}
      </div>
    )
  }

  return (
    <div className="eb-shell">
      <Sidebar
        tab={tab}
        navigate={(next) => {
          setShowLogs(false)
          setTab(next)
        }}
        status={status}
        statusError={statusError}
        hasUpdate={!!updateProgress.info?.hasUpdate}
        light={isLightTheme}
        onTheme={(theme) => void handleUpdateSettings({ theme })}
      />

      <main className="relative min-w-0 flex-1 overflow-y-auto px-6 py-5">
        <div className="mx-auto flex min-h-full max-w-5xl flex-col">
          {tab !== 'dashboard' && (
            <h1 key={tab} className="eb-title">
              {NAV_ITEMS.find((item) => item.id === tab)?.label}
            </h1>
          )}
          {(() => {
            const dashboardWarnings =
              tab === 'dashboard' && !statusError ? (status.configWarnings ?? []) : []
            const hasSysProxyWarning = dashboardWarnings.some((w) => w.code === 'SYSPROXY_FAILED')
            const hasTunWarning = dashboardWarnings.some((w) => w.code === 'TUN_AUTH_FAILED')
            const isRedundantLastError = (err: string | undefined) => {
              if (!err) return false
              const text = displayError(err)
              if (
                hasSysProxyWarning &&
                (/启用系统代理失败|系统代理/.test(text) ||
                  (!!status.systemProxyError && text.includes(displayError(status.systemProxyError))) ||
                  dashboardWarnings.some(
                    (w) => w.code === 'SYSPROXY_FAILED' && !!w.detail && text.includes(displayError(w.detail)),
                  ))
              ) {
                return true
              }
              if (
                hasTunWarning &&
                (/TUN/i.test(text) ||
                  (!!status.tunError && text.includes(displayError(status.tunError))) ||
                  dashboardWarnings.some(
                    (w) => w.code === 'TUN_AUTH_FAILED' && !!w.detail && text.includes(displayError(w.detail)),
                  ))
              ) {
                return true
              }
              return false
            }
            const topAlertParts =
              tab === 'dashboard'
                ? [loadError, statusError].filter(Boolean)
                : [loadError, tab !== 'monitor' && statusError, status.lastError].filter(Boolean)
            const dashboardLastError = isRedundantLastError(status.lastError) ? '' : status.lastError
            const dashboardSysProxyError = hasSysProxyWarning ? '' : status.systemProxyError
            const dashboardTunError = hasTunWarning ? '' : status.tunError
            const hasActionableTakeoverWarning = hasSysProxyWarning || hasTunWarning
            const hasDashboardHealthIssue =
              status.healthStatus === 'rolled_back' ||
              (status.healthStatus === 'degraded' && !hasActionableTakeoverWarning)
            const hideDashboardAnomaly =
              !statusError &&
              !dashboardLastError &&
              !dashboardSysProxyError &&
              !dashboardTunError &&
              !hasDashboardHealthIssue
            const dashboardStatus =
              tab === 'dashboard'
                ? {
                    ...status,
                    lastError: dashboardLastError,
                    systemProxyError: dashboardSysProxyError,
                    tunError: dashboardTunError,
                  }
                : status

            return (
              <>
                {topAlertParts.length > 0 && (
                  <div
                    role="alert"
                    className="mb-3 break-all rounded-xl px-3.5 py-2.5 text-xs"
                    style={{ background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }}
                  >
                    {topAlertParts.map(displayError).join(' · ')}
                  </div>
                )}
                <PendingImport refresh={refreshState} />
                {dashboardWarnings.map((w) => (
                  <div
                    role="alert"
                    key={w.code}
                    className="mb-3 flex flex-wrap items-center justify-between gap-2.5 rounded-xl border px-3.5 py-2.5 text-xs"
                    style={{
                      background: w.level === 'error' ? 'var(--eb-danger-soft)' : 'var(--eb-warn-soft)',
                      borderColor:
                        w.level === 'error'
                          ? 'color-mix(in srgb, var(--eb-danger) 26%, transparent)'
                          : 'color-mix(in srgb, var(--eb-warn) 26%, transparent)',
                      color: w.level === 'error' ? 'var(--eb-danger-ink, var(--eb-danger))' : 'var(--eb-warn-ink)',
                    }}
                  >
                    <div className="min-w-0 flex-1 break-words leading-relaxed">
                      <strong className="mr-1.5 font-semibold">{w.title}</strong>
                      <span>{displayError(w.detail)}</span>
                    </div>
                    <div className="flex shrink-0 flex-wrap items-center gap-2">
                      {w.action === 'retry_takeover' && (
                        <>
                          <button
                            disabled={busy}
                            className="eb-btn-ghost"
                            style={{ padding: '4px 10px' }}
                            onClick={() =>
                              void runServiceAction(async () => {
                                await bridge.setProxyTakeoverMode('system')
                                if (!status.connected) await bridge.connect()
                              }, '已重新申请系统代理')
                            }
                          >
                            一键重试
                          </button>
                          <button
                            disabled={busy}
                            className="eb-btn-danger"
                            style={{ padding: '4px 10px' }}
                            onClick={() => void handleEmergencyRecover()}
                          >
                            网络急救
                          </button>
                        </>
                      )}
                      {w.action === 'switch_system_proxy' && (
                        <>
                          <button
                            disabled={busy}
                            className="eb-btn-ghost"
                            style={{ padding: '4px 10px' }}
                            onClick={() => void handleInstallTunHelper()}
                          >
                            重新授权
                          </button>
                          <button
                            disabled={busy}
                            className="eb-btn-ghost"
                            style={{ padding: '4px 10px' }}
                            onClick={() => void handleChangeTakeoverMode('system')}
                          >
                            降级为系统代理
                          </button>
                        </>
                      )}
                      {w.action === 'open_logs' && (
                        <button
                          className="eb-btn-ghost"
                          style={{ padding: '4px 10px' }}
                          onClick={() => {
                            setShowLogs(true)
                            setTab('monitor')
                          }}
                        >
                          查看日志
                        </button>
                      )}
                    </div>
                  </div>
                ))}
                {tab === 'dashboard' && (
                  <DashboardView
                    state={state}
                    status={dashboardStatus}
                    trafficHistory={trafficHistory}
                    downHistory={downHistory}
                    upHistory={upHistory}
                    busy={busy}
                    statusUnknown={!!statusError}
                    hideAnomalyBanner={hideDashboardAnomaly}
                    testing={testing}
                    onToggleConnect={handleToggleConnect}
                    onChangeMode={handleChangeMode}
                    onChangeTakeoverMode={handleChangeTakeoverMode}
                    onInstallTunHelper={handleInstallTunHelper}
                    onRelaunchAsAdmin={handleRelaunchAsAdmin}
                    onSelectNode={handleSelectNode}
                    onSelectFastest={handleSelectFastest}
                    onEmergencyRecover={handleEmergencyRecover}
                    onRefreshHistory={handleRefreshTrafficHistory}
                    onResetTrafficHistory={handleResetTrafficHistory}
                    onResetGroupTrafficHistory={handleResetGroupTrafficHistory}
                    onGoNodes={() => setTab('nodes')}
                  />
                )}
              </>
            )
          })()}
          {(tab === 'nodes' || tab === 'dashboard') &&
            (speed.task?.running || (testingMode !== 'idle' && getWailsApp()?.CancelSpeedTest)) && (
              <div
                className="mb-3 flex items-center gap-3 rounded-xl border px-3.5 py-2.5 text-xs"
                style={{ background: 'var(--eb-surface-2)', borderColor: 'var(--eb-border-strong)' }}
              >
                <span>
                  {speed.task?.running
                    ? '测速中 ' + speed.task.completed + ' / ' + speed.task.total
                    : '正在启动测速…'}
                </span>
                <div className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full" style={{ background: 'var(--eb-surface-3)' }}>
                  <div
                    className={`h-full rounded-full ${speed.task?.running ? '' : 'animate-pulse'}`}
                    style={{
                      width: speed.task?.running && speed.task.total > 0
                        ? `${Math.max(4, Math.min(100, (speed.task.completed / speed.task.total) * 100))}%`
                        : '28%',
                      background: 'var(--eb-down)',
                      transition: 'width 200ms cubic-bezier(0.22, 1, 0.36, 1)',
                    }}
                  />
                </div>
                <button
                  disabled={speed.cancelling}
                  className="eb-btn-ghost"
                  style={{ padding: '3px 10px' }}
                  onClick={() => void speed.cancel()}
                >
                  {speed.cancelling ? '取消中…' : '取消'}
                </button>
              </div>
            )}
          {speed.error && (
            <div role="alert" className="mb-3 text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
              {speed.error}
            </div>
          )}
          {tab === 'nodes' && (
            <NodesView
              refreshFailures={refreshFailures}
              nodes={state.nodes.map((n) => (speed.metrics[n.id] ? { ...n, ...speed.metrics[n.id] } : n))}
              subscriptions={state.subscriptions}
              nodeOverrides={state.nodeOverrides}
              baseValues={state.baseValues}
              selectedNodeId={state.selectedNodeId}
              connected={status.connected}
              activeNodeId={status.connected ? status.activeNodeId : ''}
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
              onUpdateNodeOverride={handleUpdateNodeOverride}
              onResetNodeOverride={handleResetNodeOverride}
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
              nodes={state.nodes}
              selectedNodeName={
                state.nodes.find((node) => node.id === state.selectedNodeId)?.name ||
                status.activeNodeName ||
                '未选择'
              }
              onUpdateRouting={handleUpdateRouting}
              onChangeMode={handleChangeMode}
              onTestDomain={(input) => bridge.testDomainRoute(input)}
              onPreviewConfig={() => bridge.exportSingBoxPreview()}
              onLoadBuiltinCNDomains={() => bridge.getBuiltinCNDomainGroups()}
              onLoadServicePresets={() => bridge.getBuiltinServicePresets()}
              onSetServiceRouteNode={handleSetServiceRouteNode}
              onListProcesses={() => bridge.listRunningProcesses()}
            />
          )}
          {tab === 'monitor' && (
            <MonitorView
              connected={status.connected}
              initialLogs={showLogs}
              retry={pollTelemetry}
              lastOK={status.telemetryLastOkAt}
              error={statusError || monitorError || status.telemetryError || ''}
              logError={logError}
              connections={connections}
              logs={logs}
              nodes={state.nodes}
              presets={servicePresets}
              onQuickAddRule={handleQuickAddRule}
            />
          )}
          {tab === 'settings' && (
            <SettingsView
              restore={(path, mode) =>
                write(async () => {
                  const app = getWailsApp()
                  if (!app?.RestoreBackup) throw Error()
                  const result = await app.RestoreBackup(path, mode)
                  if (result.success) await Promise.all([refreshState(), pollTelemetry()])
                  return result
                })
              }
              busy={busy || !!statusError}
              directoryNotice={directoryNotice}
              settings={state.settings}
              status={status}
              dataDirInfo={dataDirInfo}
              appVersion={appVersion}
              lanIp={lanIp}
              updateProgress={updateProgress}
              checkingUpdate={checkingUpdate}
              onRefreshState={refreshState}
              onUpdateSettings={handleUpdateSettings}
              onInstallTunHelper={handleInstallTunHelper}
              onUninstallTunHelper={handleUninstallTunHelper}
              onRelaunchAsAdmin={handleRelaunchAsAdmin}
              onEmergencyRecover={handleEmergencyRecover}
              onOpenDataDir={handleOpenDataDir}
              onBrowseDataDir={() => bridge.browseDataDir()}
              onSwitchDataDir={changeDirectory}
              onResetDefaultDataDir={(migrate) => changeDirectory(null, migrate)}
              onCheckForUpdate={handleCheckForUpdate}
              onDownloadAndInstallUpdate={handleDownloadAndInstallUpdate}
              onOpenReleasePage={handleOpenReleasePage}
            />
          )}
        </div>

        {confirmation}
        {/* Floating Toast */}
        {toast && (
          <div
            role="status"
            className="eb-toast fixed bottom-5 right-5 z-[100] flex max-w-sm items-start gap-2 break-words rounded-xl border px-4 py-2.5 text-xs font-medium shadow-xl backdrop-blur-md"
            style={
              toast.type === 'ok'
                ? {
                    background: 'var(--eb-surface)',
                    borderColor: 'var(--eb-border-strong)',
                    color: 'var(--eb-ink)',
                  }
                : {
                    background: 'var(--eb-surface)',
                    borderColor: 'color-mix(in srgb, var(--eb-danger) 40%, transparent)',
                    color: 'var(--eb-danger-ink, var(--eb-danger))',
                  }
            }
          >
            <span
              aria-hidden="true"
              className="mt-1 inline-block size-1.5 shrink-0 rounded-full"
              style={{ background: toast.type === 'ok' ? 'var(--eb-live)' : 'var(--eb-danger)' }}
            />
            <span className="min-w-0 break-words">{toast.text}</span>
          </div>
        )}
      </main>
    </div>
  )
}
