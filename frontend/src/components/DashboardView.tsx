import {
  Activity,
  ArrowDownToLine,
  ArrowUpFromLine,
  CheckCircle2,
  Globe,
  LifeBuoy,
  Power,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Wifi,
  Zap,
} from 'lucide-react'
import type {
  AppState,
  DailyTrafficRecord,
  ProxyTakeoverMode,
  RoutingMode,
  RuntimeStatus,
} from '../types'
import { formatBytes, formatDuration, formatSpeed } from '../lib/format'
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
  onToggleConnect: () => void
  onChangeMode: (mode: RoutingMode) => void
  onChangeTakeoverMode: (mode: ProxyTakeoverMode) => void
  onInstallTunHelper: () => void
  onRelaunchAsAdmin: () => void
  onSelectFastest: () => void
  onEmergencyRecover: () => void
  onRefreshHistory: () => Promise<void>
  onResetTrafficHistory: () => Promise<boolean>
  onResetGroupTrafficHistory: (groupId: string, groupName: string) => Promise<boolean>
  onGoNodes: () => void
}

const MODE_OPTIONS: { id: RoutingMode; label: string }[] = [
  { id: 'rule', label: '智能分流' },
  { id: 'global', label: '全局代理' },
  { id: 'direct', label: '仅直连' },
]

export function DashboardView({
  state,
  status,
  trafficHistory,
  downHistory,
  upHistory,
  busy,
  testing,
  statusUnknown,
  onToggleConnect,
  onChangeMode,
  onChangeTakeoverMode,
  onInstallTunHelper,
  onRelaunchAsAdmin,
  onSelectFastest,
  onEmergencyRecover,
  onRefreshHistory,
  onResetTrafficHistory,
  onResetGroupTrafficHistory,
  onGoNodes,
}: Props) {
  const activeNode = state.nodes.find(n => n.id === (status.connected ? status.activeNodeId : state.selectedNodeId))
  const activeGroupName = activeNode
    ? (activeNode.subscriptionId
        ? state.subscriptions.find((s) => s.id === activeNode.subscriptionId)?.name
        : '') || activeNode.groupName
    : ''
  const takeoverMode: ProxyTakeoverMode = statusUnknown ? 'local' : status.connected
    ? status.tunActive ? 'tun' : status.systemProxyOn ? 'system' : 'local'
    : state.settings.tunEnabled
    ? 'tun'
    : state.settings.systemProxy
      ? 'system'
      : 'local'

  return (
    <div className="eb-dashboard space-y-6">
      {/* Top Routing Mode Switcher + Guard Status */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 shadow-xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
          {MODE_OPTIONS.map((m) => {
            const active = state.routing.mode === m.id
            return (
              <button
                key={m.id}
                onClick={() => onChangeMode(m.id)}
                className={`rounded-lg px-4 py-2 text-sm font-medium transition-all ${
                  active
                    ? 'bg-emerald-500 text-white shadow-sm shadow-emerald-500/25 dark:text-slate-950'
                    : 'text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
                }`}
              >
                {m.id === 'rule' && state.routing.ruleFinalAction === 'direct'
                  ? '智能分流 · 仅黑名单'
                  : m.label}
              </button>
            )
          })}
        </div>

        <div className="flex items-center gap-2.5">
          {(() => {
            const isHealthy = !statusUnknown && state.settings.autoHealthCheck && status.healthStatus === 'healthy'
            const isProblem =
              status.healthStatus === 'degraded' || status.healthStatus === 'rolled_back'
            return (
              <span
                title={
                  isHealthy
                    ? '防断网护航运行正常，当前网络健康'
                    : isProblem
                    ? '网络异常，请检查诊断日志'
                    : '当前没有可确认的自检结果'
                }
                className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors ${
                  isHealthy
                    ? 'border-emerald-500/35 bg-emerald-50 text-emerald-700 dark:border-emerald-500/40 dark:bg-emerald-500/15 dark:text-emerald-300'
                    : isProblem
                      ? 'border-rose-600/30 bg-rose-500 text-white shadow-xs dark:border-rose-500/40 dark:bg-rose-600 dark:text-white'
                      : 'border-slate-200 bg-white text-slate-500 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400'
                }`}
              >
                {isProblem ? (
                  <ShieldAlert className="h-3.5 w-3.5" />
                ) : (
                  <ShieldCheck className="h-3.5 w-3.5" />
                )}
                {isHealthy
                  ? '网络健康'
                  : status.healthStatus === 'rolled_back'
                    ? '网络异常（已回滚）'
                    : status.healthStatus === 'degraded'
                      ? '网络异常'
                      : statusUnknown ? '状态未知' : !state.settings.autoHealthCheck ? '自检已关闭' : '待检测'}
              </span>
            )
          })()}

          <button
            onClick={onEmergencyRecover}
              title="停止内核并尝试恢复系统网络配置"
            className="inline-flex items-center gap-1.5 rounded-full border border-rose-500/30 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-600 transition hover:bg-rose-100 dark:bg-rose-500/10 dark:text-rose-300 dark:hover:bg-rose-500/20"
          >
            <LifeBuoy className="h-3.5 w-3.5" />
            网络急救
          </button>
        </div>
      </div>

      {status.lastError && (
        <div className="flex items-center gap-3 rounded-xl border border-amber-500/35 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:bg-amber-500/10 dark:text-amber-200">
          <ShieldAlert className="h-4 w-4 shrink-0 text-amber-500 dark:text-amber-400" />
          <span>{status.lastError}</span>
        </div>
      )}

      {/* Hero One-Click Connect Card + Telemetry */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <div className="relative flex flex-col items-center justify-center overflow-hidden rounded-2xl border border-slate-200/90 bg-gradient-to-b from-white to-slate-50/90 p-6 shadow-xs dark:border-slate-800/90 dark:from-slate-900/90 dark:to-slate-950 dark:shadow-none lg:col-span-5">
          <div
            className={`pointer-events-none absolute -top-24 h-56 w-56 rounded-full blur-3xl transition-opacity duration-500 ${
              status.connected
                ? 'bg-emerald-500/15 opacity-100 dark:bg-emerald-500/20'
                : 'bg-sky-500/10 opacity-40'
            }`}
          />

          <button
            disabled={busy || status.connecting || statusUnknown}
            aria-label={status.connected ? '断开代理' : '开启代理'}
            onClick={onToggleConnect}
            className={`group relative flex h-36 w-36 items-center justify-center rounded-full border-2 transition-all duration-300 active:scale-95 disabled:opacity-60 ${
              status.connected
                ? 'border-emerald-500 bg-emerald-50 text-emerald-600 shadow-[0_0_40px_-8px_var(--eb-accent-soft)] hover:bg-emerald-100/80 dark:border-emerald-400/70 dark:bg-emerald-500/15 dark:text-emerald-300 dark:shadow-[0_0_50px_-10px_var(--eb-accent-soft)] dark:hover:bg-emerald-500/25'
                : 'border-slate-200 bg-white text-slate-600 shadow-sm hover:border-emerald-500/60 hover:text-emerald-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:shadow-none dark:hover:border-emerald-500/50 dark:hover:text-emerald-300'
            }`}
          >
            <Power
              className={`h-14 w-14 transition-transform duration-300 ${
                busy ? 'animate-pulse' : 'group-hover:scale-105'
              }`}
            />
          </button>

          <div className="mt-5 text-center">
            <div className="text-lg font-semibold text-slate-900 dark:text-slate-100">
              {statusUnknown ? '运行状态未知' : busy || status.connecting
                ? '正在处理…'
                : status.connected ? '代理内核运行中' : '点击一键开启代理'}
            </div>
            <div className="mt-1 text-xs text-slate-500 dark:text-slate-400">
              {!statusUnknown && status.connected
                ? `已运行 ${formatDuration(status.uptimeSeconds)} · ${
                    status.tunActive ? 'TUN 接管中' : status.systemProxyOn ? '系统代理接管中' : '未接管系统代理'
                  }`
                : '请核对接管方式和网络状态'}
            </div>
          </div>

          {/* Current Node Quick Pill */}
          <div className="mt-5 flex w-full items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
            <button onClick={onGoNodes} className="flex min-w-0 flex-1 items-center gap-2.5 text-left">
              <Globe className="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium text-slate-900 dark:text-slate-100">
                  {activeNode ? activeNode.name : '尚未导入节点'}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-slate-500 dark:text-slate-400">
                  {activeNode ? (
                    <>
                      {activeGroupName && (
                        <span className="rounded bg-emerald-50 px-1.5 py-0.5 font-medium text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                          {activeGroupName}
                        </span>
                      )}
                      <span className="font-mono uppercase">{activeNode.protocol}</span>
                      <span className="font-mono">
                        {activeNode.latencyMs > 0 ? `${activeNode.latencyMs} ms` : '待测速'}
                      </span>
                      {activeNode.speedBps > 0 && (
                        <span className="font-mono text-sky-600 dark:text-sky-300">
                          {formatSpeed(activeNode.speedBps)}
                        </span>
                      )}
                    </>
                  ) : (
                    <span>点击前往导入订阅或分享链接</span>
                  )}
                </div>
              </div>
            </button>
            <button
              disabled={busy || testing || !state.nodes.length}
              onClick={onSelectFastest}
              title={state.nodes.length > 6 ? '全局优选，超过 6 个节点时测延迟' : '全局优选，测试延迟与下载速度'}
              className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:border-emerald-500/50 hover:text-emerald-700 dark:border-slate-700 dark:bg-slate-800/80 dark:text-slate-200 dark:hover:text-emerald-300"
            >
              <Sparkles className="h-3.5 w-3.5" />
              自动优选
            </button>
          </div>
        </div>

        {/* Live Telemetry & Mutually Exclusive Proxy vs TUN Selector */}
        <div className="flex flex-col gap-4 lg:col-span-7">
          <div className="flex flex-1 flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800/90 dark:bg-slate-900/60 dark:shadow-none">
            <div className="mb-3 flex items-center justify-between">
              <div className="flex items-center gap-2 text-sm font-medium text-slate-800 dark:text-slate-200">
                <Activity className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                实时网络流量
              </div>
              <div className="flex items-center gap-4 text-xs font-medium">
                <span className="flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400">
                  <ArrowDownToLine className="h-3.5 w-3.5" />
                  {formatSpeed(status.downloadSpeed)}
                </span>
                <span className="flex items-center gap-1.5 text-sky-600 dark:text-sky-400">
                  <ArrowUpFromLine className="h-3.5 w-3.5" />
                  {formatSpeed(status.uploadSpeed)}
                </span>
              </div>
            </div>

            <TrafficSparkline downHistory={downHistory} upHistory={upHistory} />

            <div className="mt-3 grid grid-cols-2 gap-3 border-t border-slate-100 pt-3 text-xs dark:border-slate-800/80">
              <div className="flex items-center justify-between rounded-lg bg-slate-50 px-3 py-2 dark:bg-slate-950/60">
                <span className="text-slate-500 dark:text-slate-400">累计下载</span>
                <span className="font-mono font-medium text-slate-800 dark:text-slate-200">
                  {formatBytes(status.downloadTotal)}
                </span>
              </div>
              <div className="flex items-center justify-between rounded-lg bg-slate-50 px-3 py-2 dark:bg-slate-950/60">
                <span className="text-slate-500 dark:text-slate-400">累计上传</span>
                <span className="font-mono font-medium text-slate-800 dark:text-slate-200">
                  {formatBytes(status.uploadTotal)}
                </span>
              </div>
            </div>
          </div>

          {/* Mutually Exclusive Takeover Mode Selector */}
          <div className="space-y-2.5">
            <div className="flex items-center justify-between px-1">
              <span className="text-xs font-medium text-slate-700 dark:text-slate-300">
                代理接管方式（二选一）
              </span>
              <span className="text-[11px] text-slate-500">
                日常上网选系统代理；终端/游戏全局加速选 TUN
              </span>
            </div>

            <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,12.5rem),1fr))] gap-3">
              {/* System Proxy Option */}
              <button
                disabled={busy || statusUnknown}
                onClick={() => onChangeTakeoverMode('system')}
                className={`relative flex flex-col justify-center rounded-2xl border p-4 text-left transition ${
                  takeoverMode === 'system'
                    ? 'border-emerald-500/60 bg-emerald-50/80 shadow-xs dark:bg-emerald-500/10'
                    : 'border-slate-200 bg-white hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-slate-700'
                }`}
              >
                <div className="@container flex w-full min-w-0 items-center gap-3">
                  <div
                    className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ${
                      takeoverMode === 'system'
                        ? 'bg-emerald-500/15 text-emerald-600 dark:bg-emerald-500/20 dark:text-emerald-300'
                        : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
                    }`}
                  >
                    <Wifi className="h-5 w-5" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="relative flex flex-col items-start gap-x-1.5 gap-y-1 pr-5 text-sm font-semibold text-slate-900 @min-[15rem]:flex-row @min-[15rem]:flex-wrap @min-[15rem]:items-center dark:text-slate-100">
                      <span>系统代理</span>
                      <span className="shrink-0 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300">
                        日常推荐
                      </span>
                      {takeoverMode === 'system' && (
                        <CheckCircle2 className="absolute right-0 top-0.5 h-4 w-4 text-emerald-600 dark:text-emerald-400" />
                      )}
                    </div>
                    <div className="mt-1 text-xs leading-relaxed text-slate-500 dark:text-slate-400">
                      接管浏览器与常规软件，免管理员权限
                    </div>
                  </div>
                </div>
              </button>

              {/* TUN Global Mode Option */}
              <div
                className={`relative flex cursor-pointer flex-col justify-center rounded-2xl border p-4 text-left transition ${
                  takeoverMode === 'tun'
                    ? 'border-sky-500/60 bg-sky-50/80 shadow-xs dark:bg-sky-500/10'
                    : 'border-slate-200 bg-white hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-slate-700'
                }`}
              >
                <button type="button" aria-pressed={takeoverMode === 'tun'} disabled={busy || statusUnknown}
                  onClick={() => onChangeTakeoverMode('tun')}
                  className="@container flex w-full min-w-0 items-center gap-3 text-left">
                  <div
                    className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ${
                      takeoverMode === 'tun'
                        ? 'bg-sky-500/15 text-sky-600 dark:bg-sky-500/20 dark:text-sky-300'
                        : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
                    }`}
                  >
                    <Zap className="h-5 w-5" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="relative flex flex-col items-start gap-x-1.5 gap-y-1 pr-5 text-sm font-semibold text-slate-900 @min-[15rem]:flex-row @min-[15rem]:flex-wrap @min-[15rem]:items-center dark:text-slate-100">
                      <span>TUN 全局接管</span>
                      {status.helperRunning ? (
                        <span className="shrink-0 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-500/20 dark:text-sky-300">
                          免提权就绪
                        </span>
                      ) : status.isAdmin ? (
                        <span className="shrink-0 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300">
                          管理员就绪
                        </span>
                      ) : null}
                      {takeoverMode === 'tun' && (
                        <CheckCircle2 className="absolute right-0 top-0.5 h-4 w-4 text-sky-600 dark:text-sky-400" />
                      )}
                    </div>
                    <div className="mt-1 text-xs leading-relaxed text-slate-500 dark:text-slate-400">
                      {status.canUseTun ? '接管命令行、游戏与全部应用，防断网护航' : <span className="text-amber-800 dark:text-amber-300">全局接管需授权</span>}
                    </div>
                  </div>
                </button>

                {!status.canUseTun && (
                  <div className="mt-2 flex items-center justify-end">
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={(e) => {
                          e.stopPropagation()
                          onInstallTunHelper()
                        }}
                        title="安装或更新后台服务，之后无需提权重启"
                        className="rounded-lg border border-sky-500/40 bg-sky-50 px-2.5 py-1 text-[11px] font-medium text-sky-700 transition hover:bg-sky-100 disabled:opacity-50 dark:bg-sky-500/15 dark:text-sky-200 dark:hover:bg-sky-500/25"
                      >
                        授权安装
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={(e) => {
                          e.stopPropagation()
                          onRelaunchAsAdmin()
                        }}
                        title="临时以管理员重启（不安装后台服务）"
                        className="rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] font-medium text-slate-600 transition hover:bg-slate-100 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300"
                      >
                        提权重启
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Traffic Statistics (Local Persistent: 7d / Month / Quarter / Year) */}
      <DailyTrafficCard
        history={trafficHistory}
        subscriptions={state.subscriptions}
        onRefreshHistory={onRefreshHistory}
        onResetHistory={onResetTrafficHistory}
        onResetGroupHistory={onResetGroupTrafficHistory}
      />
    </div>
  )
}
