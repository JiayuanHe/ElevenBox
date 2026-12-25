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

export function TrafficDestinations({
  period,
  group,
  history,
  total,
  proxyOnly,
  partial,
  onIncomplete,
}: {
  period: string
  group: string
  history: DailyTrafficRecord[]
  total: number
  proxyOnly: boolean
  partial?: boolean
  onIncomplete: (value: boolean) => void
}) {
  const [tab, setTab] = useState(0)
  const [data, setData] = useState<TrafficBreakdown>()
  const [error, setError] = useState(false)
  const [helpOpen, setHelpOpen] = useState(false)
  const read = getWailsApp()?.GetTrafficBreakdown

  useEffect(() => {
    let current = true
    read?.(period, group).then(
      (value) => {
        if (current) {
          setData(value)
          setError(false)
          onIncomplete(!!value.proxyRanksIncomplete)
        }
      },
      () => {
        if (current) setError(true)
      },
    )
    return () => {
      current = false
    }
  }, [read, period, group, history, onIncomplete])

  if (error) {
    return (
      <p role="alert" className="rounded-xl px-3 py-2 text-xs" style={{ background: 'var(--eb-danger-soft)', color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
        无法读取流量去向，请刷新重试
      </p>
    )
  }
  if (!read || !data) return null
  if (!data.hasBreakdown) {
    return (
      <div className="eb-card text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
        {total > 0
          ? '所选历史时段仅保存了总流量，升级后产生的新流量将显示明细'
          : '所选时段暂无流量明细'}
      </div>
    )
  }

  const proxy = data.proxyUpload + data.proxyDownload
  const direct = data.directUpload + data.directDownload
  const missing = data.unattributedUpload + data.unattributedDownload
  const sum = proxy + direct + missing
  const pct = (n: number) => (sum ? (100 * n) / sum : 0)
  const [key, , Icon] = dimensions[tab]
  const scoped = proxyOnly && tab !== 2
  const items = scoped ? (tab === 0 ? data.proxyTopApps : data.proxyTopDomains) : data[key]
  const maxItem = Math.max(1, ...(items ?? []).map((i) => i.total))

  const segments = [
    ['代理', proxy, 'var(--eb-down)'],
    ['直连', direct, 'var(--eb-up)'],
    ['未归属', missing, 'var(--eb-border-strong)'],
  ] as const

  const circumference = 2 * Math.PI * 40
  const proxyLen = (pct(proxy) / 100) * circumference
  const directLen = (pct(direct) / 100) * circumference
  const missingLen = (pct(missing) / 100) * circumference

  return (
    <section className="eb-enter grid gap-3.5 text-xs md:grid-cols-[0.84fr_1.16fr]">
      {/* Left: Traffic Destination Donut */}
      <div className="eb-card flex flex-col justify-between gap-3">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
            流量去向
          </h3>
          <span className="text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
            经内核统计 · 全部
          </span>
        </div>

        <div className="flex flex-wrap items-center justify-center gap-5 py-1 sm:justify-start">
          <div className="relative grid size-[110px] shrink-0 place-items-center">
            <svg width="110" height="110" viewBox="0 0 110 110" aria-hidden="true">
              <circle
                cx="55"
                cy="55"
                r="40"
                fill="none"
                stroke="var(--eb-surface-3)"
                strokeWidth="13"
              />
              {proxyLen > 0 && (
                <circle
                  cx="55"
                  cy="55"
                  r="40"
                  fill="none"
                  stroke="var(--eb-down)"
                  strokeWidth="13"
                  strokeDasharray={`${proxyLen} ${circumference}`}
                  transform="rotate(-90 55 55)"
                />
              )}
              {directLen > 0 && (
                <circle
                  cx="55"
                  cy="55"
                  r="40"
                  fill="none"
                  stroke="var(--eb-up)"
                  strokeWidth="13"
                  strokeDasharray={`${directLen} ${circumference}`}
                  strokeDashoffset={-proxyLen}
                  transform="rotate(-90 55 55)"
                />
              )}
              {missingLen > 0 && (
                <circle
                  cx="55"
                  cy="55"
                  r="40"
                  fill="none"
                  stroke="var(--eb-border-strong)"
                  strokeWidth="13"
                  strokeDasharray={`${missingLen} ${circumference}`}
                  strokeDashoffset={-(proxyLen + directLen)}
                  transform="rotate(-90 55 55)"
                />
              )}
            </svg>
            <div className="pointer-events-none absolute text-center">
              <span className="block text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                {total > sum ? '有明细' : '总计'}
              </span>
              <strong className="font-mono text-xs font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
                {formatBytes(sum)}
              </strong>
            </div>
          </div>

          <div className="min-w-[140px] flex-1 space-y-2.5">
            {segments.map(([label, bytes, color]) =>
              label === '未归属' && !bytes ? null : (
                <div key={label} className="flex items-center gap-2 text-xs tabular-nums">
                  <span className="size-2 shrink-0 rounded-full" style={{ background: color }} />
                  <span style={{ color: 'var(--eb-ink-sub)' }}>{label}</span>
                  <strong className="ml-auto font-mono font-semibold" style={{ color: 'var(--eb-ink)' }}>
                    {formatBytes(bytes)}
                  </strong>
                  <span className="w-11 text-right font-mono text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                    {pct(bytes).toFixed(1)}%
                  </span>
                </div>
              ),
            )}
          </div>
        </div>
      </div>

      {/* Right: Top 10 Breakdown with ? Help Bubble */}
      <div className="eb-card flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <strong className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
              Top 10
            </strong>
            <div className="eb-seg" role="group" aria-label="排行维度">
              {dimensions.map(([id, label], i) => (
                <button
                  key={id}
                  type="button"
                  aria-pressed={tab === i}
                  onClick={() => setTab(i)}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-2">
            <span className="eb-badge rounded-md px-2 py-0.5 text-[11px] font-medium">
              {tab === 2 ? '固定仅代理' : proxyOnly ? '仅代理' : '全部流量'}
            </span>
            <span className="text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
              近似统计
            </span>
            <div
              className="relative inline-flex"
              onKeyDown={(e) => {
                if (e.key === 'Escape') setHelpOpen(false)
              }}
            >
              <button
                type="button"
                aria-label="排行统计说明"
                aria-expanded={helpOpen}
                onClick={() => setHelpOpen((v) => !v)}
                className="flex size-[19px] items-center justify-center rounded-full border text-[11px] font-bold transition"
                style={{
                  borderColor: 'var(--eb-border-strong)',
                  background: 'var(--eb-surface)',
                  color: 'var(--eb-ink-sub)',
                }}
                title="统计口径说明"
              >
                ?
              </button>
              {helpOpen && (
                <div
                  role="tooltip"
                  className="absolute right-0 top-6 z-20 w-[270px] rounded-[10px] border p-3 text-[11.5px] leading-relaxed shadow-xl"
                  style={{
                    background: 'var(--eb-surface)',
                    borderColor: 'var(--eb-border-strong)',
                    color: 'var(--eb-ink-sub)',
                  }}
                >
                  <strong className="mb-1 block" style={{ color: 'var(--eb-ink)' }}>
                    近似统计说明
                  </strong>
                  基于每秒活跃连接采样与每日 Top 50 聚合估算；仅统计经过 ElevenBox 内核的流量（不含绕过内核的本机直连）。未归属尾差来自采样间隔内已结束的短连接。
                  {partial && (
                    <p className="mt-1">部分历史仅有总量，代理统计与流量去向只包含有明细的记录。</p>
                  )}
                  {data.proxyRanksIncomplete && (
                    <p className="mt-1">所选时段缺少部分代理榜明细，应用和域名的代理排行仅统计升级后采集的数据。</p>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>

        <ol key={key} className="eb-enter space-y-2.5">
          {items?.map((item) => {
            const widthPct = Math.max(3, Math.round((item.total / maxItem) * 100))
            return (
              <li
                key={item.key}
                title={`${item.label} · 上传 ${formatBytes(item.upload)} · 下载 ${formatBytes(item.download)}`}
                className="grid grid-cols-[minmax(88px,36%)_1fr_68px] items-center gap-2.5 text-xs"
              >
                <span className="flex min-w-0 items-center gap-1.5 font-medium" style={{ color: 'var(--eb-ink)' }}>
                  <Icon size={13} className="shrink-0 opacity-60" />
                  <span className="truncate">{item.label}</span>
                </span>
                <div
                  className="h-1.5 w-full overflow-hidden rounded-full"
                  style={{ background: 'var(--eb-surface-3)' }}
                >
                  <div
                    className="h-full rounded-full transition-all duration-300"
                    style={{ width: `${widthPct}%`, background: 'var(--eb-down)', opacity: 0.88 }}
                  />
                </div>
                <span
                  className="text-right font-mono text-[11.5px] tabular-nums"
                  style={{ color: 'var(--eb-ink-sub)' }}
                >
                  {formatBytes(item.total)}
                </span>
              </li>
            )
          })}
        </ol>

        {!items?.length && (
          <p className="py-3 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
            {scoped && (!items || data.proxyRanksIncomplete)
              ? '所选时段暂无代理排行明细'
              : '未采集到该维度的记录'}
          </p>
        )}
      </div>
    </section>
  )
}
