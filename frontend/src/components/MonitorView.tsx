import { useMemo, useState } from 'react'
import { Activity, Search, Terminal, X } from 'lucide-react'
import type { ConnectionInfo, LogEntry } from '../types'
import { formatBytes } from '../lib/format'

interface Props {
  connections: ConnectionInfo[]
  logs: LogEntry[]
}

export function MonitorView({ connections, logs }: Props) {
  const [connSearch, setConnSearch] = useState('')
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
              className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500"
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

        {connections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            当前暂无活跃连接（开启代理后将自动显示实时流量明细）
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
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800/60">
                {filteredConnections.map((c) => (
                  <tr key={c.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/30">
                    <td className="px-4 py-2.5 font-mono text-slate-900 dark:text-slate-100">
                      {c.host}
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
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Core & Guard Logs */}
      <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Terminal className="h-4 w-4 text-sky-600 dark:text-sky-400" />
            内核与防断网护航日志
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            最近 {logs.length} 条记录
          </span>
        </div>
        <div className="max-h-72 space-y-1.5 overflow-y-auto bg-slate-50 p-4 font-mono text-xs dark:bg-slate-950/70">
          {logs.length === 0 ? (
            <div className="text-slate-500">暂无日志</div>
          ) : (
            [...logs].reverse().map((log, i) => (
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
                <span className="break-all text-slate-800 dark:text-slate-200">{log.message}</span>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  )
}
