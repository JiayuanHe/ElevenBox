import { getWailsApp } from '../lib/bridge'
import type { DiagnosticList, DnsRecord } from '../types'
import { useMemo, useState, useEffect, useRef } from 'react'
import { copyText, displayError } from '../lib/safety'
import { Activity, Check, Copy, Search, Terminal, X } from 'lucide-react'
import type { ConnectionInfo, LogEntry } from '../types'
import { formatBytes } from '../lib/format'

function validTarget(host: string) {
  if (!host || host.length > 253) return false
  if (host.includes(':')) {
    if (!/^[a-f0-9:]+$/i.test(host)) return false
    try { return !!new URL('http://[' + host + ']').hostname } catch { return false }
  }
  const labels = host.split('.')
  if (/^[0-9.]+$/.test(host)) return labels.length === 4 && labels.every(x => /^\d{1,3}$/.test(x) && Number(x) <= 255)
  return labels.length > 1 && labels.every(x => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(x))
}

interface Props {
  initialLogs: boolean
  connected: boolean
  retry: () => Promise<unknown>
  lastOK?: string
  error: string
  connections: ConnectionInfo[]
  logs: LogEntry[]
  onQuickAddRule: (host: string, action: 'direct' | 'proxy' | 'block') => Promise<void>
}

export function MonitorView({ error, connections: live, logs, onQuickAddRule, initialLogs, connected, retry, lastOK }: Props) {
  const [page, setPage] = useState(initialLogs ? '运行日志' : '请求与连接')
  const [filter, setFilter] = useState('全部')
  const [manual, setManual] = useState(false)
  const [hover, setHover] = useState(false)
  const [selected, setSelected] = useState<ConnectionInfo>()
  const [dns, setDns] = useState<DiagnosticList<DnsRecord>>()
  const [failed, setFailed] = useState<DiagnosticList<ConnectionInfo>>()
  const [dnsSearch, setDnsSearch] = useState('')
  const [loadError, setLoadError] = useState('')
  const version = useRef(0)
  const app = getWailsApp()
  const refresh = async (clear?: 'dns' | 'failed') => {
    const seq = ++version.current
    try {
      if (clear === 'dns') await app?.ClearDnsRecords?.()
      if (clear === 'failed') { await app?.ClearFailedConnections?.(); setSelected(undefined) }
      const [d, f] = await Promise.all([app?.GetDnsRecords?.(), app?.GetFailedConnections?.()])
      if (seq === version.current) { setDns(d); setFailed(f); setLoadError('') }
    } catch (err) { if (seq === version.current) setLoadError(displayError(err)) }
  }
  useEffect(() => {
    void refresh()
    return () => { version.current++ }
  }, [logs])
  useEffect(() => {
    if (!connected) { setSelected(undefined); setFrozen(undefined); setManual(false); setHover(false) }
  }, [connected])
  const [frozen, setFrozen] = useState<ConnectionInfo[]>()
  const latest = [...(error ? [] : live), ...(failed?.items ?? [])]
  const pause = (nextManual: boolean, nextHover: boolean) => {
    setFrozen(prev => nextManual || nextHover ? prev ?? latest : undefined)
    setManual(nextManual)
    setHover(nextHover)
  }
  const connections = (frozen ?? latest).filter(c => filter === '全部' || (filter === '失败') === (c.status === 'failed'))
  const matchingDns = dns?.items.filter(d => [d.domain,d.qtype,...d.answers,d.error].join(' ').toLowerCase().includes(dnsSearch.toLowerCase())) ?? []
  const issue = loadError || (page === 'DNS 记录' ? dns?.error : failed?.error)
  const button = 'rounded-lg px-3 py-1.5 text-xs bg-slate-100 aria-pressed:bg-emerald-100 aria-pressed:text-emerald-900 dark:bg-slate-800 dark:aria-pressed:bg-emerald-900 dark:aria-pressed:text-white'

  const [copyFailed, setCopyFailed] = useState(false)
  const [connSearch, setConnSearch] = useState('')
  const [addingKey, setAddingKey] = useState<string | null>(null)
  const [logLevelFilter, setLogLevelFilter] = useState<'all' | 'info' | 'warn' | 'error'>('all')
  const [copiedLogs, setCopiedLogs] = useState(false)

  const trimmedConnSearch = connSearch.trim().toLowerCase()

  const filteredConnections = useMemo(() => {
    if (!trimmedConnSearch) return connections
    return connections.filter((c) => {
      return (
        [c.processName,c.rulePayload,c.failReason].some(s => s?.toLowerCase().includes(trimmedConnSearch)) ||
        c.host.toLowerCase().includes(trimmedConnSearch) ||
        c.destination.toLowerCase().includes(trimmedConnSearch) ||
        (c.rule || 'default').toLowerCase().includes(trimmedConnSearch) ||
        c.chain.toLowerCase().includes(trimmedConnSearch) ||
        c.network.toLowerCase().includes(trimmedConnSearch)
      )
    })
  }, [connections, trimmedConnSearch])

  const filteredLogs = useMemo(() => {
    const rev = [...logs].reverse()
    if (logLevelFilter === 'all') return rev
    return rev.filter((l) => l.level === logLevelFilter)
  }, [logs, logLevelFilter])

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
    const text = filteredLogs.map((l) => `${l.time} [${l.level.toUpperCase()}] [${l.source}] ${displayError(l.message)}`).join('\n')
    try {
      await copyText(text)
      setCopiedLogs(true)
      setTimeout(() => setCopiedLogs(false), 1800)
    } catch {
      setCopyFailed(true)
    }
  }

  return (
    <div className="space-y-6">
      <nav className="flex gap-2">{['请求与连接','DNS 记录','运行日志'].map(name =>
        <button key={name} className={button} aria-pressed={page === name} onClick={() => { setPage(name); pause(false, false); setSelected(undefined) }}>{name}</button>)}</nav>
      {page !== '运行日志' && <div className="space-y-2 text-xs text-slate-500">
        <p>基于内核日志采集，瞬时未落日志的连接可能未收录。DNS 记录仅含可识别的日志。</p>
        {issue && <p role="alert">诊断数据读取失败 · {displayError(issue)} <button className={button} onClick={() => void refresh()}>重试</button></p>}
        {!connected && <p>连接后即可实时透视请求与分流命中情况</p>}
      </div>}
      {page === 'DNS 记录' && <section className="space-y-3 text-sm">
        <div className="flex gap-2"><input className="grow rounded-lg border p-2" placeholder="搜索域名、类型或解析结果" value={dnsSearch} onChange={e => setDnsSearch(e.target.value)} />
        <button className={button} disabled={!app?.ClearDnsRecords} onClick={() => void refresh('dns')}>清空 DNS 记录</button></div>
        {!issue && (!dns?.available ? (app?.GetDnsRecords && !dns ? '正在读取…' : 'DNS 日志采集不可用') :
          !matchingDns.length ? '暂无 DNS 记录' : matchingDns.map(d =>
          <div className="break-all rounded-xl border border-slate-400/30 p-3" key={d.id}><strong>{d.domain}</strong> · {d.qtype || '未知类型'} · {d.status === 'error' ? d.error : d.answers.join('、')}
          <p className="mt-1 text-xs text-slate-500">{d.time} · 内核日志 {d.server} {d.latencyMs != null && d.latencyMs + ' ms'}</p></div>))}
      </section>}
      {page === '请求与连接' && <>
      <div className="flex flex-wrap items-center gap-2">
        {['全部','活跃','失败'].map((f,i) => <button className={button} key={f} aria-pressed={filter === f} onClick={() => setFilter(f)}>{f} {[latest.length,error ? 0 : live.length,failed?.items.length ?? 0][i]}</button>)}
        <button className={button} onClick={() => pause(!manual,hover)}>{manual ? '继续' : '暂停'}</button>
        <button className={button} disabled={!app?.ClearFailedConnections} onClick={() => { pause(false,false); void refresh('failed') }}>清空失败记录</button>
        {hover && !manual && <small>已暂停刷新 · 移开恢复</small>}
        {connected && !failed?.available && !issue && <small>{!failed && app?.GetFailedConnections ? '正在读取…' : '失败日志采集不可用'}</small>}
      </div>
      <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Activity className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            请求与连接 ({filteredConnections.length})
          </div>

          <div className="relative flex w-full items-center sm:w-72">
            <Search className="pointer-events-none absolute left-3 h-3.5 w-3.5 text-slate-400" />
            <input
              type="text"
              value={connSearch}
              onChange={(e) => setConnSearch(e.target.value)}
              placeholder="搜索主机 / IP / 进程 / 规则 / 失败原因"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950"
            />
            {connSearch && (
              <button
                type="button"
                onClick={() => setConnSearch('')}
                title="清除搜索"
                className="absolute right-2 rounded p-0.5 text-slate-400 hover:bg-slate-200/70 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>

        {error && (
          <div role="alert" className="py-4 text-xs text-amber-600">诊断数据读取失败 · 连接数据不可用：{displayError(error)} {lastOK && "上次成功 " + lastOK} <button className={button} onClick={() => void retry()}>重试</button></div>
        )}
        {connections.length === 0 && (error || (issue && filter !== '活跃')) ? null : connections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            {filter === '失败' ? '暂无失败请求' : '暂无连接数据'}
          </div>
        ) : filteredConnections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            未找到匹配「{connSearch.trim()}」的记录
          </div>
        ) : (
          <div className="overflow-x-auto" data-live={!frozen} onMouseEnter={() => pause(manual,true)} onMouseLeave={() => pause(manual,false)}>
            <table className="w-full text-left text-xs">
              <thead className="border-b border-slate-200 bg-slate-50 text-slate-500 dark:border-slate-800/80 dark:bg-slate-950/50 dark:text-slate-400">
                <tr>
                  <th className="px-4 py-2.5 font-medium">目标主机</th>
                  <th className="px-4 py-2.5 font-medium">协议</th>
                  <th className="px-4 py-2.5 font-medium">命中规则</th>
                  <th className="px-4 py-2.5 font-medium">出站策略</th>
                  <th className="px-4 py-2.5 text-right font-medium">流量 (下 / 上)</th>
                  <th className="py-2">快捷分流（拦截请到可视化分流）</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800/60">
                {filteredConnections.map((c) => {
                  const targetHost = validTarget(c.host) ? c.host : ''
                  return (
                    <tr onClick={() => setSelected(c)} key={c.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/30">
                      <td className="px-4 py-2.5 font-mono text-slate-900 dark:text-slate-100">
                        <button className="text-left" onClick={() => setSelected(c)}>{c.host || c.destination || '未知目标'}</button>
                        <div className="flex items-center gap-1 text-slate-500">{c.appIcon?.startsWith('data:image/png;base64,') ? <img src={c.appIcon} width={16} height={16} alt="" /> : <Activity size={14} />}{c.processName || '未知'}</div>
                        {c.status === 'failed' && <div className="text-rose-500">{c.failReason} · 日志 · {c.start}</div>}
                      </td>
                      <td className="px-4 py-2.5">
                        <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                          {c.network}
                        </span>
                      </td>
                      <td className="px-4 py-2.5 text-slate-600 dark:text-slate-300">
                        {c.rule || 'default'}
                      </td>
                      <td className="px-4 py-2.5">
                        <span
                          className={`rounded-md px-2 py-0.5 text-[11px] font-medium ${
                            c.chain === 'direct'
                              ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                              : 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
                          }`}
                        >
                          {c.chain}
                        </span>
                      </td>
                      <td className="px-4 py-2.5 text-right font-mono text-slate-600 dark:text-slate-300">
                        {formatBytes(c.download)} / {formatBytes(c.upload)}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        {targetHost && (
                          <div className="inline-flex items-center gap-1" onClick={e => e.stopPropagation()}>
                            <button
                              type="button"
                              disabled={addingKey === `${targetHost}:direct`}
                              onClick={() => void handleQuickRule(targetHost, 'direct')}
                              title={`将 ${targetHost} 加入白名单（强制直连）`}
                              className="rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700 transition hover:bg-emerald-100 disabled:opacity-50 dark:border-emerald-500/30 dark:bg-emerald-500/15 dark:text-emerald-300 dark:hover:bg-emerald-500/25"
                            >
                              +白名单
                            </button>
                            <button
                              type="button"
                              disabled={addingKey === `${targetHost}:proxy`}
                              onClick={() => void handleQuickRule(targetHost, 'proxy')}
                              title={`将 ${targetHost} 加入黑名单（强制走代理）`}
                              className="rounded-md border border-sky-200 bg-sky-50 px-2 py-0.5 text-[11px] font-medium text-sky-700 transition hover:bg-sky-100 disabled:opacity-50 dark:border-sky-500/30 dark:bg-sky-500/15 dark:text-sky-300 dark:hover:bg-sky-500/25"
                            >
                              +黑名单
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
      </div>

      {selected && <aside className="fixed inset-y-0 right-0 z-40 w-96 space-y-4 overflow-auto break-all bg-white p-6 text-sm shadow-xl dark:bg-slate-900" role="dialog" aria-label="连接详情">
        <button data-dismiss className={button} onClick={() => setSelected(undefined)}>关闭详情</button>
        <h3 className="font-bold">{selected.host || '未知目标'}</h3>
        <p>目标 {selected.destination} · {selected.network || '未知协议'}</p>
        <p>规则 {selected.rule || '未知'} {selected.rulePayload}</p><p>出站链 {selected.chain || '未知'}</p>
        <p>进程 {selected.processName || '未知'} {selected.processPath}</p><p>开始 {selected.start}</p>
        <p>上传 {formatBytes(selected.upload)} · 下载 {formatBytes(selected.download)}</p>
        <p>{selected.failReason} · {selected.source === 'log' ? '内核日志' : '连接快照'}</p>
        {validTarget(selected.host) && <div className="flex gap-2">{(['direct','proxy'] as const).map(a => <button key={a} disabled={!!addingKey} className={button} onClick={() => void handleQuickRule(selected.host,a)}>{a === 'direct' ? '+白名单' : '+黑名单'}</button>)}</div>}
      </aside>}
      </>}
      {page === '运行日志' && (
      <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Terminal className="h-4 w-4 text-sky-600 dark:text-sky-400" />
            内核与防断网护航日志
            <span className="text-xs font-normal text-slate-400">({filteredLogs.length})</span>
          </div>

          <div className="flex flex-wrap items-center gap-1.5 text-xs">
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
                onClick={() => setLogLevelFilter(lv.id)}
                className={`rounded-lg border px-2 py-1 text-[11px] font-medium transition ${
                  logLevelFilter === lv.id
                    ? 'border-slate-900 bg-slate-900 text-white dark:border-slate-100 dark:bg-slate-100 dark:text-slate-950'
                    : 'border-slate-200 bg-slate-50 text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-950 dark:text-slate-400 dark:hover:text-slate-100'
                }`}
              >
                {lv.label}
              </button>
            ))}

            {filteredLogs.length > 0 && (
              <button
                type="button"
                onClick={() => void handleCopyLogs()}
                className="ml-1 inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-medium text-slate-600 transition hover:border-emerald-500/50 hover:text-emerald-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:hover:text-emerald-300"
              >
                {copiedLogs ? (
                  <>
                    <Check className="h-3 w-3 text-emerald-500" />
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
        {copyFailed && <p role="alert" className="text-xs text-rose-600">复制失败，请手动选择日志内容。</p>}
        <div className="max-h-72 select-text space-y-1.5 overflow-y-auto bg-slate-50 p-4 font-mono text-xs dark:bg-slate-950/70">
          {filteredLogs.length === 0 ? (
            <div className="text-slate-500">暂无匹配日志</div>
          ) : (
            filteredLogs.map((log, i) => (
              <div key={`${log.time}-${i}`} className="flex gap-2.5 leading-relaxed">
                <span className="shrink-0 text-slate-400 dark:text-slate-500">{log.time}</span>
                <span
                  className={`shrink-0 uppercase ${
                    log.level === 'error'
                      ? 'text-rose-600 dark:text-rose-400'
                      : log.level === 'warn'
                        ? 'text-amber-600 dark:text-amber-400'
                        : 'text-emerald-600 dark:text-emerald-400'
                  }`}
                >
                  [{log.source}]
                </span>
                <span className="break-all text-slate-800 dark:text-slate-200">{displayError(log.message)}</span>
              </div>
            ))
          )}
        </div>
      </div>)}
    </div>
  )
}
