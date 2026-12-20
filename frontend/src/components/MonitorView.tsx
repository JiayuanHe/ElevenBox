import { useMemo, useState } from 'react'
import { copyText, displayError } from '../lib/safety'
import { Activity, Check, Copy, Search, Terminal, X } from 'lucide-react'
import type { ConnectionInfo, LogEntry } from '../types'
import { formatBytes } from '../lib/format'

interface Props {
  error: string
  connections: ConnectionInfo[]
  logs: LogEntry[]
  onQuickAddRule: (host: string, action: 'direct' | 'proxy' | 'block') => Promise<void>
}

export function MonitorView({ error, connections, logs, onQuickAddRule }: Props) {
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
      {/* Live Connections */}
      <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Activity className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            实时活跃连接 (
            {trimmedConnSearch
              ? `${filteredConnections.length} / ${connections.length}`
              : connections.length}
            )
          </div>

          <div className="relative flex w-full items-center sm:w-72">
            <Search className="pointer-events-none absolute left-3 h-3.5 w-3.5 text-slate-400" />
            <input
              type="text"
              value={connSearch}
              onChange={(e) => setConnSearch(e.target.value)}
              placeholder="搜索主机 / IP / 规则 / 出站 / 协议"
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

        {error ? (
          <div role="alert" className="py-4 text-xs text-amber-600">连接数据不可用：{displayError(error)}</div>
        ) : connections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            暂无连接数据，请确认代理与监控接口运行正常
          </div>
        ) : filteredConnections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            未找到匹配「{connSearch.trim()}」的活跃连接
          </div>
        ) : (
          <div className="overflow-x-auto">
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
                  const targetHost = c.host || c.destination.split(':')[0] || ''
                  return (
                    <tr key={c.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/30">
                      <td className="px-4 py-2.5 font-mono text-slate-900 dark:text-slate-100">
                        {c.host || c.destination}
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
                          <div className="inline-flex items-center gap-1">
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

      {/* Core & Guard Logs */}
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
      </div>
    </div>
  )
}
