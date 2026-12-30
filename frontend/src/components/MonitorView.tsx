import { getWailsApp } from '../lib/bridge'
import type { DiagnosticList, DnsRecord, ConnectionInfo, LogEntry, NodeItem, ServicePreset } from '../types'
import { formatOutboundChain, isDirectChain } from '../lib/outboundChain'
import { useMemo, useState, useEffect, useRef } from 'react'
import { copyText, displayError } from '../lib/safety'
import { Activity, Check, Copy, Search, X } from 'lucide-react'
import { formatBytes } from '../lib/format'

function validTarget(host: string) {
  if (!host || host.length > 253) return false
  if (host.includes(':')) {
    if (!/^[a-f0-9:]+$/i.test(host)) return false
    try {
      return !!new URL('http://[' + host + ']').hostname
    } catch {
      return false
    }
  }
  const labels = host.split('.')
  if (/^[0-9.]+$/.test(host)) {
    return labels.length === 4 && labels.every((x) => /^\d{1,3}$/.test(x) && Number(x) <= 255)
  }
  return (
    labels.length > 1 &&
    labels.every((x) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(x))
  )
}

interface Props {
  initialLogs: boolean
  connected: boolean
  retry: () => Promise<unknown>
  lastOK?: string
  error: string
  logError: string
  connections?: ConnectionInfo[]
  logs: LogEntry[]
  nodes: NodeItem[]
  presets: ServicePreset[]
  onQuickAddRule: (host: string, action: 'direct' | 'proxy' | 'block') => Promise<void>
}

type DiagTab = 'active' | 'failed' | 'dns' | 'logs'

export function MonitorView({
  error,
  logError,
  connections: live,
  logs,
  nodes,
  presets,
  onQuickAddRule,
  initialLogs,
  connected,
  retry,
  lastOK,
}: Props) {
  const [tab, setTab] = useState<DiagTab>(initialLogs ? 'logs' : 'active')
  const [manual, setManual] = useState(false)
  const [hover, setHover] = useState(false)
  const [selected, setSelected] = useState<ConnectionInfo>()
  const [dns, setDns] = useState<DiagnosticList<DnsRecord>>()
  const [failed, setFailed] = useState<DiagnosticList<ConnectionInfo>>()
  const [search, setSearch] = useState('')
  const [loadError, setLoadError] = useState('')
  const [copyFailed, setCopyFailed] = useState(false)
  const [addingKey, setAddingKey] = useState<string | null>(null)
  const [logLevelFilter, setLogLevelFilter] = useState<'all' | 'info' | 'warn' | 'error'>('all')
  const [copiedLogs, setCopiedLogs] = useState(false)
  const [frozen, setFrozen] = useState<ConnectionInfo[]>()
  const version = useRef(0)
  const app = getWailsApp()

  const refresh = async (clear?: 'dns' | 'failed') => {
    const seq = ++version.current
    try {
      if (clear === 'dns') await app?.ClearDnsRecords?.()
      if (clear === 'failed') {
        await app?.ClearFailedConnections?.()
        setSelected(undefined)
      }
      const [d, f] = await Promise.all([app?.GetDnsRecords?.(), app?.GetFailedConnections?.()])
      if (seq === version.current) {
        setDns(d)
        setFailed(f)
        setLoadError('')
      }
    } catch (err) {
      if (seq === version.current) setLoadError(displayError(err))
    }
  }

  useEffect(() => {
    void refresh()
    return () => {
      version.current++
    }
  }, [logs])

  useEffect(() => {
    if (!connected) {
      setSelected(undefined)
      setFrozen(undefined)
      setManual(false)
      setHover(false)
    }
  }, [connected])

  const liveRows = connected ? live ?? [] : []
  const failedRows = failed?.items ?? []
  const pause = (nextManual: boolean, nextHover: boolean) => {
    setFrozen((prev) => (nextManual || nextHover ? prev ?? liveRows : undefined))
    setManual(nextManual)
    setHover(nextHover)
  }

  const displayedLive = connected ? frozen ?? liveRows : []
  const directCount = displayedLive.filter(c => isDirectChain(c.chain)).length
  const proxyCount = displayedLive.length - directCount
  const issue = tab === 'dns' ? loadError || dns?.error
    : tab === 'failed' ? loadError || failed?.error : tab === 'logs' ? logError : ''

  const q = search.trim().toLowerCase()

  const filteredActive = useMemo(() => {
    if (!q) return displayedLive
    return displayedLive.filter(
      (c) =>
        [c.processName, c.rulePayload, c.failReason].some((s) => s?.toLowerCase().includes(q)) ||
        c.host.toLowerCase().includes(q) ||
        c.destination.toLowerCase().includes(q) ||
        (c.rule || 'default').toLowerCase().includes(q) ||
        c.chain.toLowerCase().includes(q) ||
        formatOutboundChain(c.chain, nodes, presets).toLowerCase().includes(q) ||
        c.network.toLowerCase().includes(q),
    )
  }, [displayedLive, q, nodes, presets])

  const filteredFailed = useMemo(() => {
    if (!q) return failedRows
    return failedRows.filter(
      (c) =>
        [c.processName, c.failReason].some((s) => s?.toLowerCase().includes(q)) ||
        c.host.toLowerCase().includes(q) ||
        c.destination.toLowerCase().includes(q),
    )
  }, [failedRows, q])

  const matchingDns = useMemo(() => {
    const items = dns?.items ?? []
    if (!q) return items
    return items.filter((d) =>
      [d.domain, d.qtype, ...d.answers, d.error].join(' ').toLowerCase().includes(q),
    )
  }, [dns, q])

  const filteredLogs = useMemo(() => {
    const rev = [...logs].reverse()
    const byLevel = logLevelFilter === 'all' ? rev : rev.filter((l) => l.level === logLevelFilter)
    if (!q) return byLevel
    return byLevel.filter(
      (l) => l.message.toLowerCase().includes(q) || l.source.toLowerCase().includes(q),
    )
  }, [logs, logLevelFilter, q])

  const handleQuickRule = async (host: string, action: 'direct' | 'proxy') => {
    const key = `${host}:${action}`
    setAddingKey(key)
    try {
      await onQuickAddRule(host, action)
    } finally {
      setAddingKey(null)
    }
  }

  const handleCopyLogs = async () => {
    setCopyFailed(false)
    setCopiedLogs(false)
    const text = filteredLogs
      .map((l) => `${l.time} [${l.level.toUpperCase()}] [${l.source}] ${displayError(l.message)}`)
      .join('\n')
    try {
      await copyText(text)
      setCopiedLogs(true)
      setTimeout(() => setCopiedLogs(false), 1800)
    } catch {
      setCopyFailed(true)
    }
  }

  const switchTab = (next: DiagTab) => {
    setTab(next)
    pause(false, false)
    setSelected(undefined)
  }

  return (
    <div className="space-y-4">
      {/* Top 4-Tile Monospace KPI Summary */}
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <div className="eb-card" style={{ padding: '11px 14px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            活跃连接
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
            {displayedLive.length}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '11px 14px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            代理连接
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
            {proxyCount}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '11px 14px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            直连连接
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
            {directCount}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '11px 14px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            近期失败
          </div>
          <div
            className="mt-0.5 font-mono text-[18px] font-bold tabular-nums"
            style={{ color: failedRows.length > 0 ? 'var(--eb-warn-ink)' : 'var(--eb-ink)' }}
          >
            {failedRows.length}
          </div>
        </div>
      </div>

      {/* Main Swiss Diagnostics Table Card */}
      <div className="eb-card flex flex-col gap-3" style={{ padding: '14px 16px' }}>
        {/* Segmented Tab Bar + Search + Pause/Clear Actions */}
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="eb-seg eb-monitor-tabs flex-wrap tabular-nums" role="tablist" aria-label="诊断视图">
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'active'}
              aria-pressed={tab === 'active'}
              onClick={() => switchTab('active')}
            >
              活跃连接 ({displayedLive.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'failed'}
              aria-pressed={tab === 'failed'}
              onClick={() => switchTab('failed')}
            >
              失败记录 ({failedRows.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'dns'}
              aria-pressed={tab === 'dns'}
              onClick={() => switchTab('dns')}
            >
              DNS 查询 ({dns?.items.length ?? 0})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'logs'}
              aria-pressed={tab === 'logs'}
              onClick={() => switchTab('logs')}
            >
              运行日志 ({logs.length})
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative flex w-48 items-center">
              <Search
                className="pointer-events-none absolute left-2.5 h-3.5 w-3.5"
                style={{ color: 'var(--eb-ink-muted)' }}
              />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="筛选应用或域名..."
                className="eb-inp w-full"
                style={{ height: '30px', paddingLeft: '28px', paddingRight: '24px', fontSize: '12px' }}
              />
              {search && (
                <button
                  type="button"
                  onClick={() => setSearch('')}
                  title="清除筛选"
                  className="absolute right-1.5 rounded p-0.5"
                  style={{ color: 'var(--eb-ink-muted)' }}
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>

            {tab === 'active' && (
              <button
                type="button"
                className="eb-btn-ghost"
                style={{ padding: '5px 10px' }}
                disabled={!manual && !displayedLive.length}
                onClick={() => pause(!manual, hover)}
              >
                {manual ? '恢复采样' : '暂停采样'}
              </button>
            )}
            {tab === 'failed' && (
              <button
                type="button"
                className="eb-btn-ghost"
                style={{ padding: '5px 10px' }}
                disabled={!app?.ClearFailedConnections}
                onClick={() => {
                  if (!window.confirm('确定清空失败记录？此操作无法撤销。')) return
                  pause(false, false)
                  void refresh('failed')
                }}
              >
                清空失败记录
              </button>
            )}
            {tab === 'dns' && (
              <button
                type="button"
                className="eb-btn-ghost"
                style={{ padding: '5px 10px' }}
                disabled={!app?.ClearDnsRecords}
                onClick={() => {
                  if (!window.confirm('确定清空 DNS 记录？此操作无法撤销。')) return
                  void refresh('dns')
                }}
              >
                清空 DNS 记录
              </button>
            )}
            {tab === 'logs' && filteredLogs.length > 0 && (
              <button
                type="button"
                className="eb-btn-ghost"
                style={{ padding: '5px 10px' }}
                onClick={() => void handleCopyLogs()}
              >
                {copiedLogs ? (
                  <>
                    <Check className="h-3 w-3" style={{ color: 'var(--eb-live)' }} />
                    已复制
                  </>
                ) : (
                  <>
                    <Copy className="h-3 w-3" />
                    复制日志
                  </>
                )}
              </button>
            )}
          </div>
        </div>

        {/* Status / Coverage Hints */}
        {tab === 'active' && (
          <div
            className="flex h-7 min-w-0 items-center gap-2 text-xs"
            style={{ color: error ? 'var(--eb-warn-ink)' : 'var(--eb-ink-muted)' }}
          >
            {error ? (
              <>
                <span role="alert" className="min-w-0 truncate" title={displayError(error)}>
                  {displayedLive.length > 0 ? '显示上次快照 · ' : ''}
                  诊断数据读取失败 · 连接数据不可用：{displayError(error)} {lastOK && `上次成功 ${lastOK}`}
                </span>
                <button type="button" className="eb-btn-ghost shrink-0" style={{ padding: '3px 9px' }} onClick={() => void retry()}>
                  重试
                </button>
              </>
            ) : !connected ? '连接后即可实时透视请求与分流命中情况'
              : manual ? '已暂停刷新 · 点击恢复采样继续'
              : hover ? '已暂停刷新 · 移开恢复'
              : '每秒刷新 · 鼠标移入列表可暂停'}
          </div>
        )}
        {!connected && (tab === 'dns' || tab === 'failed') && (
          <div className="text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
            连接后即可实时透视请求与分流命中情况
          </div>
        )}
        {issue && (
          <div
            role="alert"
            className="flex flex-wrap items-center gap-2 rounded-lg px-3 py-2 text-xs"
            style={{ background: 'var(--eb-danger-soft)', color: 'var(--eb-danger-ink, var(--eb-danger))' }}
          >
            <span>诊断数据读取失败 · {displayError(issue)}</span>
            <button type="button" className="eb-btn-ghost" style={{ padding: '3px 9px' }} onClick={() => void (tab === 'logs' ? retry() : refresh())}>
              重试
            </button>
          </div>
        )}

        {/* Keep the table and hover hit area mounted across snapshot changes. */}
        {tab === 'active' && (
          <div
            className="min-h-40 overflow-x-auto"
            onMouseEnter={() => { if (filteredActive.length) pause(manual, true) }}
            onMouseLeave={() => pause(manual, false)}
          >
            <table className="eb-table eb-active-table">
              <colgroup>
                <col style={{ width: '12%' }} />
                <col style={{ width: '21%' }} />
                <col style={{ width: '11%' }} />
                <col />
                <col style={{ width: '18%' }} />
                <col style={{ width: 166 }} />
              </colgroup>
              <thead>
                <tr>
                  <th>应用</th>
                  <th>目标地址</th>
                  <th>规则</th>
                  <th>去向</th>
                  <th className="text-right">下载 / 上传</th>
                  <th className="text-right">快捷分流</th>
                </tr>
              </thead>
              <tbody>
                {!filteredActive.length && (
                  <tr>
                    <td colSpan={6} className="text-center" style={{ padding: '40px 0', color: 'var(--eb-ink-muted)' }}>
                      {displayedLive.length ? `未找到匹配「${search.trim()}」的连接`
                        : error ? '暂时无法获取连接，请重试'
                        : connected && !live ? '正在读取连接…' : '暂无连接数据'}
                    </td>
                  </tr>
                )}
                {filteredActive.map((c) => {
                  const targetHost = validTarget(c.host) ? c.host : ''
                  const isDirect = isDirectChain(c.chain)
                  const readableChain = formatOutboundChain(c.chain, nodes, presets)
                  return (
                    <tr key={c.id} onClick={() => setSelected(c)} className="cursor-pointer">
                      <td className="font-semibold">
                        <div className="flex items-center gap-1.5">
                          {c.appIcon?.startsWith('data:image/png;base64,') ? (
                            <img src={c.appIcon} width={15} height={15} alt="" className="shrink-0" />
                          ) : (
                            <Activity size={13} className="shrink-0 opacity-55" />
                          )}
                          <span className="max-w-[88px] truncate">{c.processName || '未知'}</span>
                        </div>
                      </td>
                      <td className="max-w-[175px] truncate font-mono" title={c.host || c.destination}>
                        <button type="button" className="max-w-[calc(100%-36px)] truncate text-left align-bottom" onClick={() => setSelected(c)}>
                          {c.host || c.destination || '未知目标'}
                        </button>
                        <span className="ml-1 text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                          {c.network}
                        </span>
                      </td>
                      <td className="max-w-[108px] truncate" title={c.rule || 'default'} style={{ color: 'var(--eb-ink-sub)' }}>{c.rule || 'default'}</td>
                      <td>
                        <span className={isDirect ? 'eb-badge-direct' : 'eb-badge-proxy eb-chain-label'} title={readableChain}>
                          {readableChain}
                        </span>
                      </td>
                      <td className="truncate text-right font-mono tabular-nums" title={`${formatBytes(c.download)} / ${formatBytes(c.upload)}`} style={{ color: 'var(--eb-ink-sub)' }}>
                        {formatBytes(c.download)} / {formatBytes(c.upload)}
                      </td>
                      <td className="whitespace-nowrap text-right" onClick={(e) => e.stopPropagation()}>
                        {targetHost && (
                          <div className="inline-flex items-center gap-1">
                            <button
                              type="button"
                              disabled={addingKey === `${targetHost}:direct`}
                              onClick={() => void handleQuickRule(targetHost, 'direct')}
                              className="eb-btn-ghost"
                              style={{ padding: '2px 7px', fontSize: '11px' }}
                            >
                              + 强制直连
                            </button>
                            <button
                              type="button"
                              disabled={addingKey === `${targetHost}:proxy`}
                              onClick={() => void handleQuickRule(targetHost, 'proxy')}
                              className="eb-btn-ghost"
                              style={{ padding: '2px 7px', fontSize: '11px' }}
                            >
                              + 强制代理
                            </button>
                          </div>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}

        {/* Tab 2: Failed Connections Table */}
        {tab === 'failed' && !issue && (
          connected && !failed?.available ? (
            <div className="py-10 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
              {!failed && app?.GetFailedConnections ? '正在读取…' : '失败日志采集不可用'}
            </div>
          ) : filteredFailed.length === 0 ? (
            <div className="py-10 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
              暂无失败请求
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="eb-table">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>目标地址</th>
                    <th>状态</th>
                    <th>原因说明</th>
                    <th className="text-right">快捷分流</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredFailed.map((c) => {
                    const targetHost = validTarget(c.host) ? c.host : ''
                    return (
                      <tr key={c.id} onClick={() => setSelected(c)} className="cursor-pointer">
                        <td className="font-mono" style={{ color: 'var(--eb-ink-muted)' }}>
                          {c.start || '—'}
                        </td>
                        <td className="font-mono">
                          <button type="button" className="text-left" onClick={() => setSelected(c)}>
                            {c.host || c.destination || '未知目标'}
                          </button>
                        </td>
                        <td>
                          <span className="eb-badge-err">连接失败</span>
                        </td>
                        <td style={{ color: 'var(--eb-ink-sub)' }}>{c.failReason || '未知原因'}</td>
                        <td className="text-right" onClick={(e) => e.stopPropagation()}>
                          {targetHost && (
                            <div className="inline-flex items-center gap-1">
                              <button
                                type="button"
                                disabled={addingKey === `${targetHost}:direct`}
                                onClick={() => void handleQuickRule(targetHost, 'direct')}
                                className="eb-btn-ghost"
                                style={{ padding: '2px 7px', fontSize: '11px' }}
                              >
                                + 强制直连
                              </button>
                              <button
                                type="button"
                                disabled={addingKey === `${targetHost}:proxy`}
                                onClick={() => void handleQuickRule(targetHost, 'proxy')}
                                className="eb-btn-ghost"
                                style={{ padding: '2px 7px', fontSize: '11px' }}
                              >
                                + 强制代理
                              </button>
                            </div>
                          )}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )
        )}

        {/* Tab 3: DNS Query Table */}
        {tab === 'dns' && !issue && (
          !dns?.available ? (
            <div className="py-10 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
              {app?.GetDnsRecords && !dns ? '正在读取…' : 'DNS 日志采集不可用'}
            </div>
          ) : matchingDns.length === 0 ? (
            <div className="py-10 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
              暂无 DNS 记录
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="eb-table">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>域名</th>
                    <th>类型</th>
                    <th>解析结果</th>
                    <th className="text-right">耗时</th>
                  </tr>
                </thead>
                <tbody>
                  {matchingDns.map((d) => (
                    <tr key={d.id}>
                      <td className="font-mono" style={{ color: 'var(--eb-ink-muted)' }}>
                        {d.time}
                      </td>
                      <td className="font-mono font-semibold">{d.domain}</td>
                      <td>
                        <span className="eb-badge-direct">{d.qtype || '未知'}</span>
                      </td>
                      <td className="break-all font-mono" style={{ color: d.status === 'error' ? 'var(--eb-danger-ink, var(--eb-danger))' : 'var(--eb-ink-sub)' }}>
                        {d.status === 'error' ? d.error : d.answers.join('、')}
                      </td>
                      <td className="text-right font-mono tabular-nums" style={{ color: 'var(--eb-ink-muted)' }}>
                        {d.latencyMs != null ? `${d.latencyMs} ms` : '—'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        )}

        {/* Tab 4: Runtime Logs */}
        {tab === 'logs' && (
          <div className="space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="eb-seg" role="group" aria-label="日志级别">
                {(
                  [
                    { id: 'all', label: '全部' },
                    { id: 'info', label: 'INFO' },
                    { id: 'warn', label: 'WARN' },
                    { id: 'error', label: 'ERROR' },
                  ] as const
                ).map((lv) => (
                  <button
                    key={lv.id}
                    type="button"
                    aria-pressed={logLevelFilter === lv.id}
                    onClick={() => setLogLevelFilter(lv.id)}
                  >
                    {lv.label}
                  </button>
                ))}
              </div>
              {copyFailed && (
                <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
                  复制失败，请手动选择日志内容。
                </p>
              )}
            </div>

            <div
              className="max-h-80 select-text space-y-1.5 overflow-y-auto rounded-xl border p-3.5 font-mono text-xs"
              style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }}
            >
              {filteredLogs.length === 0 ? (
                <div style={{ color: 'var(--eb-ink-muted)' }}>暂无匹配日志</div>
              ) : (
                filteredLogs.map((log, i) => (
                  <div key={`${log.time}-${i}`} className="flex gap-2.5 leading-relaxed">
                    <span className="shrink-0" style={{ color: 'var(--eb-ink-muted)' }}>
                      {log.time}
                    </span>
                    <span
                      className="shrink-0 uppercase font-semibold"
                      style={{
                        color:
                          log.level === 'error'
                            ? 'var(--eb-danger-ink, var(--eb-danger))'
                            : log.level === 'warn'
                              ? 'var(--eb-warn-ink)'
                              : 'var(--eb-live-ink)',
                      }}
                    >
                      [{log.source}]
                    </span>
                    <span className="break-all" style={{ color: 'var(--eb-ink)' }}>
                      {displayError(log.message)}
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>

      {/* Connection Detail Slide-over Drawer */}
      {selected && (
        <aside
          className="fixed inset-y-0 right-0 z-40 w-96 space-y-3 overflow-auto break-all border-l p-6 text-sm shadow-2xl"
          style={{
            background: 'var(--eb-surface)',
            borderColor: 'var(--eb-border-strong)',
            color: 'var(--eb-ink)',
          }}
          role="dialog"
          aria-label="连接详情"
        >
          <div className="flex items-center justify-between">
            <h3 className="font-bold">{selected.host || '未知目标'}</h3>
            <button data-dismiss className="eb-btn-ghost" onClick={() => setSelected(undefined)}>
              关闭详情
            </button>
          </div>
          <div className="space-y-1.5 text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
            <p>
              目标 <span className="font-mono" style={{ color: 'var(--eb-ink)' }}>{selected.destination}</span> ·{' '}
              {selected.network || '未知协议'}
            </p>
            <p>
              规则 <span style={{ color: 'var(--eb-ink)' }}>{selected.rule || '未知'}</span> {selected.rulePayload}
            </p>
            <p>
              出站链 <span style={{ color: 'var(--eb-ink)' }}>{formatOutboundChain(selected.chain, nodes, presets)}</span>
            </p>
            <p>
              进程 <span style={{ color: 'var(--eb-ink)' }}>{selected.processName || '未知'}</span>{' '}
              {selected.processPath}
            </p>
            <p>开始 {selected.start}</p>
            <p className="font-mono">
              上传 {formatBytes(selected.upload)} · 下载 {formatBytes(selected.download)}
            </p>
            <p>
              {selected.failReason} · {selected.source === 'log' ? '内核日志' : '连接快照'}
            </p>
          </div>
          {validTarget(selected.host) && (
            <div className="flex gap-2 pt-2">
              {(['direct', 'proxy'] as const).map((a) => (
                <button
                  key={a}
                  type="button"
                  disabled={!!addingKey}
                  className="eb-btn-ghost"
                  onClick={() => void handleQuickRule(selected.host, a)}
                >
                  {a === 'direct' ? '+ 强制直连' : '+ 强制代理'}
                </button>
              ))}
            </div>
          )}
        </aside>
      )}
    </div>
  )
}
