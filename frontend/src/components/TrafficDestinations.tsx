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

export function TrafficDestinations({ period, group, history, total, proxyOnly, onIncomplete }: {
  period: string; group: string; history: DailyTrafficRecord[]; total: number; proxyOnly: boolean; onIncomplete: (value: boolean) => void
}) {
  const [tab, setTab] = useState(0)
  const [data, setData] = useState<TrafficBreakdown>()
  const [error, setError] = useState(false)
  const read = getWailsApp()?.GetTrafficBreakdown
  useEffect(() => {
    let current = true
    read?.(period, group).then(value => {
      if (current) { setData(value); setError(false); onIncomplete(!!value.proxyRanksIncomplete) }
    }, () => { if (current) setError(true) })
    return () => { current = false }
  }, [read, period, group, history, onIncomplete])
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
  const scoped = proxyOnly && tab !== 2
  const items = scoped ? (tab === 0 ? data.proxyTopApps : data.proxyTopDomains) : data[key]
  const segments = [
    ['代理', proxy, 'var(--eb-accent)'], ['直连', direct, 'var(--eb-direct)'], ['未归属', missing, '#94a3b8'],
  ] as const
  return <section className="eb-enter grid gap-5 border-t border-slate-400/25 pt-4 text-xs md:grid-cols-[2fr_3fr]">
    <div>
      <h3 className="mb-4 text-sm font-semibold">流量去向 <span className="eb-badge ml-2 rounded-md px-2 py-1 text-xs font-normal">固定显示全部流量</span></h3>
      <div className="flex flex-col items-center gap-4">
        <div className="relative grid size-32 place-items-center">
          <div className="absolute inset-0 rounded-full" aria-hidden style={{
            background: 'conic-gradient(var(--eb-accent) ' + pct(proxy) + '%, var(--eb-direct) 0 ' + pct(proxy + direct) + '%, #94a3b8 0)',
            mask: 'radial-gradient(closest-side, transparent 70%, black 72%)',
          }} />
          <div className="text-center">{total > sum ? '有明细流量' : '全部流量'}<strong className="block text-sm">{formatBytes(sum)}</strong></div>
        </div>
        <div className="w-full max-w-56 space-y-2">{segments.map(([label, bytes, color]) =>
          label === '未归属' && !bytes ? null : <div key={label} className="flex items-center gap-2 tabular-nums">
            <span className="size-2 rounded-full" style={{ background: color }} />{label} <span className="ml-auto">{formatBytes(bytes)}</span><span className="w-12 text-right">{pct(bytes).toFixed(1)}%</span>
          </div>)}</div>
      </div>
    </div>
    <div>
      <div className="flex flex-wrap items-center gap-2">
        <strong>Top 10</strong>
        {dimensions.map(([id, label], i) => <button className="eb-choice" key={id} aria-pressed={tab === i} onClick={() => setTab(i)}>{label}</button>)}
        <span className="eb-badge ml-auto rounded-md px-2 py-1">{tab === 2 ? '固定仅代理' : proxyOnly ? '仅代理' : '全部流量'}</span>
      </div>
      <p className="my-3">近似统计 · 按活跃连接采样估算</p>
      <ol key={key} className="eb-enter space-y-2">
        {items?.map(item => <li className="flex items-center gap-2" key={item.key} title={item.label + ' · 上传 ' + formatBytes(item.upload) + ' · 下载 ' + formatBytes(item.download)}>
          <Icon size={14} /><span className="w-2/5 truncate">{item.label}</span>
          <progress className="h-2 min-w-0 flex-1 accent-[var(--eb-accent)]" value={item.total} max={Math.max(1, ...items.map(i => i.total))} />
          <span className="w-20 text-right tabular-nums">{formatBytes(item.total)}</span>
        </li>)}
      </ol>
      {!items?.length && <p>{scoped && (!items || data.proxyRanksIncomplete)
        ? '所选时段暂无代理排行明细' : '未采集到该维度的记录'}</p>}
    </div>
  </section>
}
