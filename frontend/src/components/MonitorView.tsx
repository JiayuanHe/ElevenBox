import { Activity, Terminal } from 'lucide-react'
import type { ConnectionInfo, LogEntry } from '../types'
import { formatBytes } from '../lib/format'

interface Props {
  connections: ConnectionInfo[]
  logs: LogEntry[]
}

export function MonitorView({ connections, logs }: Props) {
  return (
    <div className="space-y-6">
      {/* Live Connections */}
      <div className="rounded-2xl border border-slate-800 bg-slate-900/60 overflow-hidden">
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
            <Activity className="h-4 w-4 text-emerald-400" />
            实时活跃连接 ({connections.length})
          </div>
          <span className="text-xs text-slate-400">可直观查看每条流量命中的分流规则与出站</span>
        </div>

        {connections.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-500">
            当前暂无活跃连接（开启代理后将自动显示实时流量明细）
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-slate-800/80 bg-slate-950/50 text-slate-400">
                <tr>
                  <th className="px-4 py-2.5 font-medium">目标主机</th>
                  <th className="px-4 py-2.5 font-medium">协议</th>
                  <th className="px-4 py-2.5 font-medium">命中规则</th>
                  <th className="px-4 py-2.5 font-medium">出站策略</th>
                  <th className="px-4 py-2.5 font-medium text-right">流量 (下 / 上)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {connections.map((c) => (
                  <tr key={c.id} className="hover:bg-slate-800/30">
                    <td className="px-4 py-2.5 font-mono text-slate-100">{c.host}</td>
                    <td className="px-4 py-2.5">
                      <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[11px] text-slate-300">
                        {c.network}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-slate-300">{c.rule || 'default'}</td>
                    <td className="px-4 py-2.5">
                      <span
                        className={`rounded-md px-2 py-0.5 text-[11px] font-medium ${
                          c.chain === 'direct'
                            ? 'bg-emerald-500/15 text-emerald-300'
                            : 'bg-sky-500/15 text-sky-300'
                        }`}
                      >
                        {c.chain}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-right font-mono text-slate-300">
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
      <div className="rounded-2xl border border-slate-800 bg-slate-900/60 overflow-hidden">
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
            <Terminal className="h-4 w-4 text-sky-400" />
            内核与防断网护航日志
          </div>
          <span className="text-xs text-slate-400">最近 {logs.length} 条记录</span>
        </div>
        <div className="max-h-72 overflow-y-auto bg-slate-950/70 p-4 font-mono text-xs space-y-1.5">
          {logs.length === 0 ? (
            <div className="text-slate-500">暂无日志</div>
          ) : (
            [...logs].reverse().map((log, i) => (
              <div key={`${log.time}-${i}`} className="flex gap-2.5 leading-relaxed">
                <span className="shrink-0 text-slate-500">{log.time}</span>
                <span
                  className={`shrink-0 uppercase ${
                    log.level === 'error'
                      ? 'text-rose-400'
                      : log.level === 'warn'
                        ? 'text-amber-400'
                        : 'text-emerald-400'
                  }`}
                >
                  [{log.source}]
                </span>
                <span className="break-all text-slate-200">{log.message}</span>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  )
}
