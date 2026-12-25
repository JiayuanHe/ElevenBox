import { useEffect, useMemo, useState } from 'react'
import {
  LifeBuoy,
  Power,
  ShieldAlert,
  Sparkles,
  X,
} from 'lucide-react'
import type {
  AppState,
  DailyTrafficRecord,
  ProxyTakeoverMode,
  RoutingMode,
  RuntimeStatus,
  TrafficBreakdown,
} from '../types'
import { formatBytes, formatDuration, formatSpeed, nodeRegionCode } from '../lib/format'
import { getWailsApp } from '../lib/bridge'
import { TrafficSparkline } from './TrafficSparkline'
import { DailyTrafficCard } from './DailyTrafficCard'

interface Props {
  state: AppState
  status: RuntimeStatus
  trafficHistory: DailyTrafficRecord[]
  downHistory: number[]
  upHistory: number[]
  busy: boolean
  testing: boolean
  statusUnknown: boolean
  hideAnomalyBanner?: boolean
  onToggleConnect: () => void
  onChangeMode: (mode: RoutingMode) => void
  onChangeTakeoverMode: (mode: ProxyTakeoverMode) => void
  onInstallTunHelper: () => void
  onRelaunchAsAdmin: () => void
  onSelectNode: (id: string) => void
  onSelectFastest: () => void
  onEmergencyRecover: () => void
  onRefreshHistory: () => Promise<void>
  onResetTrafficHistory: () => Promise<boolean>
  onResetGroupTrafficHistory: (groupId: string, groupName: string) => Promise<boolean>
  onGoNodes: () => void
}

const MODE_OPTIONS: { id: RoutingMode; label: string }[] = [
  { id: 'rule', label: '智能分流' },
  { id: 'global', label: '全局' },
  { id: 'direct', label: '直连' },
]

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

export function DashboardView({
  state,
  status,
  trafficHistory,
  downHistory,
  upHistory,
  busy,
  testing,
  statusUnknown,
  hideAnomalyBanner = false,
  onToggleConnect,
  onChangeMode,
  onChangeTakeoverMode,
  onInstallTunHelper,
  onRelaunchAsAdmin,
  onSelectNode,
  onSelectFastest,
  onEmergencyRecover,
  onRefreshHistory,
  onResetTrafficHistory,
  onResetGroupTrafficHistory,
  onGoNodes,
}: Props) {
  const [showFullStats, setShowFullStats] = useState(false)
  const [showTunGuide, setShowTunGuide] = useState(false)
  const [previewBreakdown, setPreviewBreakdown] = useState<TrafficBreakdown | null>(null)

  const readBreakdown = getWailsApp()?.GetTrafficBreakdown
  useEffect(() => {
    if (showFullStats || !readBreakdown) return
    let alive = true
    readBreakdown('this_month', 'all').then(
      (res) => {
        if (alive) setPreviewBreakdown(res)
      },
      () => {
        /* Keep Bento clean on preview error */
      },
    )
    return () => {
      alive = false
    }
  }, [showFullStats, readBreakdown, trafficHistory])

  const activeNodeId = status.connected ? status.activeNodeId : state.selectedNodeId
  const activeNode = state.nodes.find((n) => n.id === activeNodeId)

  const quickSwitchNodes = useMemo(() => {
    if (state.nodes.length <= 1) return []
    const excludeId = activeNode?.id ?? activeNodeId
    const indexed = state.nodes
      .map((node, index) => ({ node, index }))
      .filter(({ node }) => node.id !== excludeId)
    indexed.sort((a, b) => {
      const aPinned = a.node.pinned ? 1 : 0
      const bPinned = b.node.pinned ? 1 : 0
      if (aPinned !== bPinned) return bPinned - aPinned
      const aValid = a.node.latencyMs > 0
      const bValid = b.node.latencyMs > 0
      if (aValid && bValid && a.node.latencyMs !== b.node.latencyMs) {
        return a.node.latencyMs - b.node.latencyMs
      }
      if (aValid !== bValid) return aValid ? -1 : 1
      return a.index - b.index
    })
    return indexed.slice(0, 2).map(({ node }) => node)
  }, [state.nodes, activeNode?.id, activeNodeId])

  const takeoverMode: ProxyTakeoverMode = statusUnknown
    ? 'local'
    : status.connected
      ? status.tunActive
        ? 'tun'
        : status.systemProxyOn
          ? 'system'
          : 'local'
      : state.settings.tunEnabled
        ? 'tun'
        : state.settings.systemProxy
          ? 'system'
          : 'local'

  const hasAnomaly =
    !hideAnomalyBanner &&
    (statusUnknown ||
      status.healthStatus === 'degraded' ||
      status.healthStatus === 'rolled_back' ||
      Boolean(status.lastError || status.systemProxyError || status.tunError))

  const anomalyBadgeText =
    status.healthStatus === 'rolled_back'
      ? '网络异常（已回滚）'
      : statusUnknown
        ? '状态未知'
        : '网络异常'

  const { monthProxy, monthRatio, todayProxy } = useMemo(() => {
    const now = new Date()
    const monthPrefix = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-`
    const todayKey = `${monthPrefix}${pad2(now.getDate())}`
    let mProxy = 0
    let mDetail = 0
    let mAll = 0
    let tProxy = 0
    let tAll = 0
    let hasDetail = false
    for (const rec of trafficHistory) {
      if (!rec.date.startsWith(monthPrefix)) continue
      const all = (rec.upload || 0) + (rec.download || 0)
      mAll += all
      if (rec.detailBytes && rec.proxy) {
        hasDetail = true
        mProxy += (rec.proxy.upload || 0) + (rec.proxy.download || 0)
        mDetail += rec.detailBytes
      }
      if (rec.date === todayKey) {
        tAll += all
        if (rec.detailBytes && rec.proxy) {
          tProxy += (rec.proxy.upload || 0) + (rec.proxy.download || 0)
        }
      }
    }
    const ratio = mDetail > 0 ? Math.min(100, Math.round((mProxy / mDetail) * 100)) : null
    return {
      monthProxy: hasDetail ? mProxy : mAll,
      monthRatio: ratio,
      todayProxy: hasDetail ? tProxy : tAll,
    }
  }, [trafficHistory])

  const top3Apps = useMemo(() => {
    const src = previewBreakdown?.proxyTopApps?.length
      ? previewBreakdown.proxyTopApps
      : previewBreakdown?.topApps ?? []
    return src.slice(0, 3)
  }, [previewBreakdown])

  const maxTop3 = Math.max(1, ...top3Apps.map((item) => item.total))

  if (showFullStats) {
    return (
      <div className="eb-dashboard flex flex-1 flex-col">
        <DailyTrafficCard
          history={trafficHistory}
          subscriptions={state.subscriptions}
          onRefreshHistory={onRefreshHistory}
          onResetHistory={onResetTrafficHistory}
          onResetGroupHistory={onResetGroupTrafficHistory}
          onBack={() => setShowFullStats(false)}
        />
      </div>
    )
  }

  const takeoverLabel = status.tunActive
    ? 'TUN 全局'
    : status.systemProxyOn
      ? '系统代理'
      : takeoverMode === 'tun'
        ? 'TUN 全局'
        : '系统代理'

  const handleSelectTun = () => {
    if (!status.canUseTun) {
      setShowTunGuide(true)
      return
    }
    onChangeTakeoverMode('tun')
  }

  return (
    <div className="eb-dashboard flex flex-1 flex-col gap-3.5">
      {/* Anomaly bar (ONLY shown on network anomaly / rollback / error / unknown) */}
      {hasAnomaly && (
        <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border px-3.5 py-2 text-xs"
          style={{
            background: 'var(--eb-danger-soft)',
            borderColor: 'color-mix(in srgb, var(--eb-danger) 26%, transparent)',
            color: 'var(--eb-danger-ink, var(--eb-danger))',
          }}>
          <span className="inline-flex items-center gap-1.5 font-semibold">
            <ShieldAlert className="h-3.5 w-3.5 shrink-0" />
            {anomalyBadgeText}
            {status.lastError ? ` · ${status.lastError}` : ''}
          </span>
          <button
            type="button"
            onClick={onEmergencyRecover}
            title="停止内核并尝试恢复系统网络配置"
            className="eb-btn-danger"
            style={{ padding: '4px 10px' }}
          >
            <LifeBuoy className="h-3.5 w-3.5" />
            网络急救
          </button>
        </div>
      )}

      {/* Main 1-Screen Swiss Bento Grid */}
      <div className="grid flex-1 min-h-0 grid-cols-1 gap-3.5 md:grid-cols-[minmax(0,0.88fr)_minmax(0,1.26fr)]">
        {/* Left Hero Control Card (Plan 1: Precision Dial + Quick-Switch Capsules) */}
        <div
          className="eb-card flex min-w-0 flex-col items-center justify-between gap-3"
          style={{ padding: '16px' }}
        >
          {/* Top Full-Width 3-Segment Routing Mode Switcher */}
          <div className="eb-seg eb-seg-3" role="group" aria-label="分流模式">
            {MODE_OPTIONS.map((m) => (
              <button
                key={m.id}
                type="button"
                aria-pressed={state.routing.mode === m.id}
                onClick={() => onChangeMode(m.id)}
              >
                {m.id === 'rule' && state.routing.ruleFinalAction === 'direct'
                  ? '智能分流 · 仅黑名单'
                  : m.label}
              </button>
            ))}
          </div>

          {/* Center Precision Dial Power Button + Sole Live Breathing Dot Status */}
          <div className="flex flex-col items-center text-center">
            <div className="eb-dial-stage">
              <span className="eb-dial-ticks" aria-hidden="true" />
              <button
                type="button"
                data-connecting={status.connecting}
                disabled={busy || status.connecting || statusUnknown}
                aria-label={status.connected ? '断开代理' : '开启代理'}
                onClick={onToggleConnect}
                className={`eb-power group z-[2] flex h-[126px] w-[126px] items-center justify-center rounded-full active:scale-95 ${
                  status.connected ? 'eb-powered' : ''
                }`}
              >
                <Power
                  strokeWidth={1.9}
                  className={`h-[46px] w-[46px] transition-transform duration-200 ${
                    busy ? 'animate-pulse' : 'group-hover:scale-105'
                  }`}
                />
              </button>
            </div>

            <div
              className="mt-0.5 inline-flex items-center gap-2 text-[16.5px] font-bold tracking-tight"
              style={{ color: 'var(--eb-ink)' }}
            >
              <span className={`eb-live-dot ${status.connected && !statusUnknown ? '' : 'idle'}`} />
              <span>
                {statusUnknown
                  ? '运行状态未知'
                  : busy || status.connecting
                    ? '正在处理…'
                    : status.connected
                      ? '保护已开启'
                      : '点击一键开启'}
              </span>
            </div>
            <div className="mt-0.5 font-mono text-xs tabular-nums" style={{ color: 'var(--eb-ink-sub)' }}>
              {!statusUnknown && status.connected
                ? `${formatDuration(status.uptimeSeconds)} · ${takeoverLabel}`
                : '当前待机 · 点击立即加速'}
            </div>
          </div>

          {/* Bottom Current Node Card + Quick-Switch Capsules */}
          <div className="w-full min-w-0">
            {/* Minimal Current Node Strip */}
            <div
              className="flex w-full min-w-0 items-center justify-between gap-2.5 rounded-[9px] border px-3 py-2.5"
              style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }}
            >
              <button
                type="button"
                onClick={onGoNodes}
                className="flex min-w-0 flex-1 items-center gap-2.5 text-left"
              >
                <div className="eb-flag">
                  {activeNode ? nodeRegionCode(activeNode.name, activeNode.protocol) : '—'}
                </div>
                <div className="min-w-0 flex-1">
                  <div
                    className="truncate text-[13px] font-semibold"
                    style={{ color: 'var(--eb-ink)' }}
                  >
                    {activeNode ? activeNode.name : '尚未导入节点'}
                  </div>
                  <div className="mt-0.5 flex min-w-0 items-center gap-1 overflow-hidden whitespace-nowrap text-[11px]" style={{ color: 'var(--eb-ink-sub)' }}>
                    {activeNode ? (
                      <>
                        <span
                          className="shrink-0 whitespace-nowrap font-mono font-semibold tabular-nums"
                          style={{
                            color:
                              activeNode.latencyMs > 0 && activeNode.latencyMs < 150
                                ? 'var(--eb-live-ink)'
                                : activeNode.latencyMs >= 150
                                  ? 'var(--eb-warn-ink)'
                                  : 'var(--eb-ink-muted)',
                          }}
                        >
                          {activeNode.latencyMs > 0 ? `${activeNode.latencyMs} ms` : '待测速'}
                        </span>
                        <span className="shrink-0">·</span>
                        <span className="min-w-0 truncate whitespace-nowrap font-mono uppercase text-[10.5px]">
                          {activeNode.speedBps > 0 ? formatSpeed(activeNode.speedBps) : activeNode.protocol}
                        </span>
                      </>
                    ) : (
                      <span className="truncate">点击导入订阅或节点</span>
                    )}
                  </div>
                </div>
              </button>

              <div className="flex shrink-0 items-center gap-1.5">
                <button
                  type="button"
                  disabled={busy || testing || !state.nodes.length}
                  onClick={onSelectFastest}
                  title={state.nodes.length > 6 ? '全局优选（测延迟）' : '全局优选（测延迟与网速）'}
                  aria-label="自动优选"
                  className="eb-btn-ghost"
                  style={{ padding: '6px 8px' }}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  onClick={onGoNodes}
                  className="eb-btn-ghost"
                  style={{ padding: '5px 11px' }}
                >
                  换线
                </button>
              </div>
            </div>

            {quickSwitchNodes.length > 0 && (
              <div className="eb-quick-nodes" aria-label="快捷换线">
                {quickSwitchNodes.map((node) => (
                  <button
                    key={node.id}
                    type="button"
                    disabled={busy}
                    title={`切换至 ${node.name}`}
                    onClick={() => onSelectNode(node.id)}
                    className="eb-q-chip"
                  >
                    <span className="min-w-0 flex-1 overflow-hidden text-ellipsis whitespace-nowrap">{node.name}</span>
                    {node.latencyMs > 0 && (
                      <span
                        className="shrink-0 font-mono text-[11px] font-semibold tabular-nums"
                        style={{
                          color: node.latencyMs < 150 ? 'var(--eb-live-ink)' : 'var(--eb-warn-ink)',
                        }}
                      >
                        {node.latencyMs} ms
                      </span>
                    )}
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* Right Column: Live Wave + 2-Col Compact Row + Top 3 Preview */}
        <div className="grid min-h-0 min-w-0 grid-rows-[minmax(132px,1fr)_auto_auto] gap-3">
          {/* Top Right: Pure Smooth Bezier Dual-Wave Live Network Traffic */}
          <div className="eb-card flex min-w-0 flex-col justify-start gap-2" style={{ padding: '13px 15px' }}>
            <div className="flex items-center justify-between gap-2">
              <span className="whitespace-nowrap text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
                实时网络流量
              </span>
              <div className="inline-flex shrink-0 items-center gap-3 font-mono text-xs font-semibold tabular-nums whitespace-nowrap">
                <span className="eb-down inline-flex items-center gap-1">
                  <span aria-hidden="true" className="inline-block h-[2px] w-2 rounded-full" style={{ background: 'var(--eb-wave-down)' }} />
                  ↓ {formatSpeed(status.downloadSpeed)}
                </span>
                <span className="eb-up inline-flex items-center gap-1">
                  <span aria-hidden="true" className="inline-block h-[2px] w-2" style={{ background: 'repeating-linear-gradient(90deg, var(--eb-wave-up) 0 3px, transparent 3px 5px)' }} />
                  ↑ {formatSpeed(status.uploadSpeed)}
                </span>
              </div>
            </div>
            <TrafficSparkline
              downHistory={downHistory}
              upHistory={upHistory}
              connected={status.connected}
            />
          </div>

          {/* Middle Right: 2-Column Compact Strip (Takeover Toggle + Monthly Proxy Traffic) */}
          <div className="grid min-w-0 grid-cols-2 gap-3">
            {/* Compact Takeover Mode Switcher */}
            <div className="eb-card flex min-w-0 flex-col justify-between gap-2" style={{ padding: '12px 11px' }}>
              <span className="whitespace-nowrap text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
                代理接管方式
              </span>
              <div className="eb-seg eb-seg-2" role="group" aria-label="代理接管方式">
                <button
                  type="button"
                  disabled={busy || statusUnknown}
                  aria-pressed={takeoverMode === 'system'}
                  onClick={() => onChangeTakeoverMode('system')}
                >
                  系统代理
                </button>
                <button
                  type="button"
                  disabled={busy || statusUnknown}
                  aria-pressed={takeoverMode === 'tun'}
                  onClick={handleSelectTun}
                >
                  TUN 全局
                </button>
              </div>
            </div>

            {/* Monthly Proxy Traffic + Ratio + Today */}
            <div className="eb-card flex min-w-0 flex-col justify-between gap-1.5" style={{ padding: '12px 12px' }}>
              <div className="flex items-center justify-between gap-2">
                <span className="whitespace-nowrap text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
                  本月代理
                </span>
                {monthRatio !== null && (
                  <span
                    className="shrink-0 whitespace-nowrap font-mono text-[11px] font-semibold tabular-nums"
                    style={{ color: 'var(--eb-live-ink)' }}
                  >
                    {monthRatio}%
                  </span>
                )}
              </div>
              <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
                <span
                  className="shrink-0 whitespace-nowrap font-mono font-bold leading-tight tabular-nums"
                  style={{ color: 'var(--eb-ink)', fontSize: 'clamp(15.5px, 1.8vw, 18px)' }}
                >
                  {formatBytes(monthProxy)}
                </span>
                <span
                  className="shrink-0 whitespace-nowrap font-mono text-[11px] leading-tight tabular-nums"
                  style={{ color: 'var(--eb-ink-muted)' }}
                >
                  今日 {formatBytes(todayProxy)}
                </span>
              </div>
            </div>
          </div>

          {/* Bottom Right: Top 3 Proxy Apps Preview + Expand Full Stats Link */}
          <div className="eb-card flex min-w-0 flex-col justify-start gap-2.5" style={{ padding: '13px 15px' }}>
            <div className="flex items-center justify-between gap-2">
              <span className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
                代理应用 Top 3
              </span>
              <button
                type="button"
                onClick={() => setShowFullStats(true)}
                className="eb-link-clean"
              >
                完整统计与趋势 ↗
              </button>
            </div>

            {top3Apps.length > 0 ? (
              <div className="flex flex-col gap-2.5">
                {top3Apps.map((app) => {
                  const pct = Math.max(4, Math.round((app.total / maxTop3) * 100))
                  return (
                    <div
                      key={app.key}
                      className="grid grid-cols-[minmax(80px,108px)_1fr_64px] items-center gap-2.5 text-xs"
                    >
                      <span className="truncate font-medium" style={{ color: 'var(--eb-ink)' }}>
                        {app.label}
                      </span>
                      <div
                        className="h-1.5 overflow-hidden rounded-full"
                        style={{ background: 'var(--eb-surface-3)' }}
                      >
                        <div
                          className="h-full rounded-full"
                          style={{ width: `${pct}%`, background: 'var(--eb-down)', opacity: 0.85 }}
                        />
                      </div>
                      <span
                        className="text-right font-mono text-[11.5px] tabular-nums"
                        style={{ color: 'var(--eb-ink-sub)' }}
                      >
                        {formatBytes(app.total)}
                      </span>
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="flex flex-1 items-center justify-between text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
                <span>开启代理产生流量后，将在此展示本月代理应用排行</span>
                <button
                  type="button"
                  onClick={() => setShowFullStats(true)}
                  className="eb-link-clean shrink-0"
                >
                  查看历史
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Lightweight TUN Authorization Guide Dialog (only appears when clicking unauthorized TUN) */}
      {showTunGuide && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="TUN 全局接管授权引导"
          onClick={() => setShowTunGuide(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-md space-y-4 rounded-2xl border p-5 shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold" style={{ color: 'var(--eb-ink)' }}>
                  启用 TUN 全局接管需要系统授权
                </h3>
                <p className="mt-1 text-xs leading-relaxed" style={{ color: 'var(--eb-ink-sub)' }}>
                  为了之后启动、切换模式和断开都不用再输密码，现在需要一次系统授权。授权完成后，日常使用将全程免密。
                </p>
              </div>
              <button
                type="button"
                data-dismiss
                onClick={() => setShowTunGuide(false)}
                className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                style={{ color: 'var(--eb-ink-muted)' }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2">
              <button
                type="button"
                data-dismiss
                onClick={() => setShowTunGuide(false)}
                className="eb-btn-ghost"
              >
                取消
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setShowTunGuide(false)
                  onRelaunchAsAdmin()
                }}
                className="eb-btn-ghost"
              >
                提权重启
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setShowTunGuide(false)
                  onInstallTunHelper()
                }}
                className="eb-btn-solid"
              >
                授权安装
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
