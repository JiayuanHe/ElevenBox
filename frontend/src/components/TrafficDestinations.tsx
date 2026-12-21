import { useEffect, useState } from 'react'
import type { DailyTrafficRecord, TrafficBreakdown } from '../types'
import { getWailsApp } from '../lib/bridge'
import { formatBytes } from '../lib/format'
import { AppWindow, Globe, Server } from 'lucide-react'

const dimensions = [
  ['topApps', '按应用', AppWindow],
  ['topDomains', '按域名', Globe],
  ['topNodes', '按节点', Server],
] as const

export function TrafficDestinations({ period, group, history, total }: {
  period: string; group: string; history: DailyTrafficRecord[]; total: number
}) {
  const [tab, setTab] = useState(0)
  const [data, setData] = useState<TrafficBreakdown>()
  const [error, setError] = useState(false)
  const read = getWailsApp()?.GetTrafficBreakdown
  useEffect(() => {
    let current = true
    read?.(period, group).then(value => {
      if (current) { setData(value); setError(false) }
    }, () => { if (current) setError(true) })
    return () => { current = false }
  }, [read, period, group, history])
  if (error) return <p role="alert">无法读取流量去向，请刷新重试</p>
  if (!read || !data) return null
  if (!data.hasBreakdown) return <p className="text-xs">{total > 0
    ? '所选历史时段仅保存了总流量，升级后产生的新流量将显示明细'
    : '所选时段暂无流量明细'}</p>
  const proxy = data.proxyUpload + data.proxyDownload
  const direct = data.directUpload + data.directDownload
  const missing = data.unattributedUpload + data.unattributedDownload
  const sum = proxy + direct + missing
  const pct = (n: number) => sum ? 100 * n / sum : 0
  const [key, , Icon] = dimensions[tab]
  const items = data[key]
  const segments = [
    ['代理', proxy, 'var(--eb-accent)'], ['直连', direct, 'var(--eb-direct)'], ['未归属', missing, '#94a3b8'],
  ] as const
  return <section className="eb-enter grid gap-5 border-t border-slate-400/25 pt-4 text-xs lg:grid-cols-[2fr_3fr]">
    <div>
      <h3 className="mb-4 text-sm font-semibold">流量去向</h3>
      <div className="flex flex-wrap items-center gap-4">
        <div className="size-24 rounded-full" aria-hidden style={{
          background: 'conic-gradient(var(--eb-accent) ' + pct(proxy) + '%, var(--eb-direct) 0 ' + pct(proxy + direct) + '%, #94a3b8 0)',
          mask: 'radial-gradient(closest-side, transparent 68%, black 70%)',
        }} />
        <div className="space-y-2">{segments.map(([label, bytes, color]) =>
          label === '未归属' && !bytes ? null : <div key={label} className="flex items-center gap-2 tabular-nums">
            <span className="size-2 rounded-full" style={{ background: color }} />{label} {formatBytes(bytes)} · {pct(bytes).toFixed(1)}%
          </div>)}</div>
      </div>
      {total > sum && <p className="mt-3">占比仅统计升级后有明细的流量。</p>}
    </div>
    <div>
      <div className="flex flex-wrap items-center gap-2">
        <strong>Top 10</strong>
        {dimensions.map(([id, label], i) => <button className="eb-choice" key={id} aria-pressed={tab === i} onClick={() => setTab(i)}>{label}</button>)}
      </div>
      <p className="my-3">近似统计（含其他项） · 基于活跃采样与每日 Top 50 聚合估算</p>
      <ol key={key} className="eb-enter space-y-2">
        {items.map(item => <li className="flex items-center gap-2" key={item.key} title={item.label + ' · 上传 ' + formatBytes(item.upload) + ' · 下载 ' + formatBytes(item.download)}>
          <Icon size={14} /><span className="w-2/5 truncate">{item.label}</span>
          <progress className="h-2 min-w-0 flex-1" value={item.total} max={Math.max(1, ...items.map(i => i.total))} />
          <span className="w-20 text-right tabular-nums">{formatBytes(item.total)}</span>
        </li>)}
      </ol>
      {!items.length && <p>未采集到该维度的记录</p>}
    </div>
  </section>
}
