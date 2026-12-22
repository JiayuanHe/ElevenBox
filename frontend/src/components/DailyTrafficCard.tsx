import { TrafficDestinations } from './TrafficDestinations'
import { useMemo, useState } from 'react'
import {
  AlertTriangle,
  BarChart3,
  Calendar,
  Folder,
  Info,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react'
import type { DailyTrafficRecord, SubscriptionItem } from '../types'
import { formatBytes } from '../lib/format'

export type TrafficPeriod =
  | '7d'
  | 'this_month'
  | 'last_month'
  | 'this_quarter'
  | 'last_quarter'
  | 'this_year'

interface Props {
  history: DailyTrafficRecord[]
  subscriptions: SubscriptionItem[]
  onRefreshHistory: () => Promise<void>
  onResetHistory: () => Promise<boolean>
  onResetGroupHistory: (groupId: string, groupName: string) => Promise<boolean>
}

type ClearTarget = { kind: 'all' } | { kind: 'group'; id: string; name: string } | null

interface BarBucket {
  key: string
  label: string
  tooltipTitle: string
  isCurrent: boolean
  upload: number
  download: number
  total: number
  showAxisLabel: boolean
}

const PERIOD_OPTIONS: { id: TrafficPeriod; label: string }[] = [
  { id: '7d', label: '近 7 天' },
  { id: 'this_month', label: '本月' },
  { id: 'last_month', label: '上个月' },
  { id: 'this_quarter', label: '本季度' },
  { id: 'last_quarter', label: '上个季度' },
  { id: 'this_year', label: '本年' },
]

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

function formatDateKey(d: Date): string {
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
}

function localDateKey(offsetDays: number): string {
  const d = new Date()
  d.setDate(d.getDate() + offsetDays)
  return formatDateKey(d)
}

function daysInMonth(year: number, monthIndex: number): number {
  return new Date(year, monthIndex + 1, 0).getDate()
}

function bucketFor(rec: DailyTrafficRecord | undefined, dim: string) {
  return dim === 'all' ? rec : rec?.byGroup?.[dim]
}

function getRecordTrafficForDim(rec: DailyTrafficRecord | undefined, dim: string, proxyOnly: boolean) {
  const bucket = bucketFor(rec, dim)
  const bytes = proxyOnly ? (bucket?.detailBytes ? bucket.proxy : undefined) : bucket
  return { up: bytes?.upload ?? 0, down: bytes?.download ?? 0 }
}

const scopeKey = 'elevenbox.traffic.scope'

function TrafficInfo({ partial, ranks }: { partial: boolean; ranks: boolean }) {
  const [open, setOpen] = useState(false)
  return <div className="relative" onMouseEnter={() => setOpen(true)} onMouseLeave={() => setOpen(false)}
    onBlur={() => setOpen(false)} onKeyDown={e => { if (e.key === 'Escape') setOpen(false) }}>
    <button type="button" className="flex p-1 text-slate-500 dark:text-slate-400"
      aria-label="流量统计说明" aria-expanded={open} aria-describedby={open ? 'traffic-help' : undefined}
      onFocus={e => { if (e.target.matches(':focus-visible')) setOpen(true) }}
      onClick={() => setOpen(true)}><Info size={16} /></button>
    {open && <div id="traffic-help" role="tooltip" className="absolute -left-24 top-full z-30 w-72 rounded-xl border border-slate-200 bg-white p-3 text-xs leading-5 text-slate-700 shadow-lg dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200">
      仅统计经过 sing-box 内核的流量，统计结果不等同于套餐账单。未归属流量不计入代理。
      {partial && <p>部分历史仅有总量，代理统计与流量去向只包含有明细的记录。</p>}
      {ranks && <p>所选时段缺少部分代理榜明细，应用和域名的代理排行仅统计升级后采集的数据。</p>}
    </div>}
  </div>
}

export function DailyTrafficCard({
  history,
  subscriptions,
  onRefreshHistory,
  onResetHistory,
  onResetGroupHistory,
}: Props) {
  const [proxyOnly, setProxyOnly] = useState(() => {
    try { return localStorage.getItem(scopeKey) !== 'all' } catch { return true }
  })
  const [ranksIncomplete, setRanksIncomplete] = useState(false)
  function changeScope(proxy: boolean) {
    setProxyOnly(proxy)
    try { localStorage.setItem(scopeKey, proxy ? 'proxy' : 'all') } catch { /* Session only */ }
  }
  const [period, setPeriod] = useState<TrafficPeriod>('this_month')
  const [dimension, setDimension] = useState<string>('all')
  const [refreshing, setRefreshing] = useState(false)
  const [clearTarget, setClearTarget] = useState<ClearTarget>(null)
  const [clearing, setClearing] = useState(false)

  // Always resolve latest group name from subscriptions first so group renames propagate immediately
  const subNameMap = useMemo(() => {
    const map = new Map<string, string>()
    subscriptions.forEach((s) => map.set(s.id, s.name))
    return map
  }, [subscriptions])

  const groupIdsWithTraffic = useMemo(() => {
    const set = new Set<string>()
    history.forEach((rec) => {
      if (!rec.byGroup) return
      Object.entries(rec.byGroup).forEach(([id, b]) => {
        if (b.upload > 0 || b.download > 0) {
          set.add(id)
        }
      })
    })
    return set
  }, [history])

  const groupOptions = useMemo(() => {
    const map = new Map<string, string>()
    subscriptions.forEach((s) => map.set(s.id, s.name))
    history.forEach((rec) => {
      if (!rec.byGroup) return
      Object.entries(rec.byGroup).forEach(([id, bucket]) => {
        if (!map.has(id)) {
          map.set(id, bucket.groupName || (id === 'ungrouped' ? '未分组节点' : id))
        }
      })
    })
    return Array.from(map.entries()).map(([id, name]) => ({ id, name }))
  }, [history, subscriptions])

  const effectiveDim =
    dimension === 'all' || groupOptions.some((g) => g.id === dimension) ? dimension : 'all'

  const {
    fullTotal, partial, unavailable, todayUnavailable, todayPartial,
    bars,
    periodLabel,
    periodSubtitle,
    periodUpload,
    periodDownload,
    todayTotal,
    groupBreakdown,
    isDenseDaily,
  } = useMemo(() => {
    const now = new Date()
    const curYear = now.getFullYear()
    const curMonth = now.getMonth() // 0-11
    const curQuarter = Math.floor(curMonth / 3) // 0-3
    const todayKey = formatDateKey(now)
    const curMonthPrefix = `${curYear}-${pad2(curMonth + 1)}`

    const byDate = new Map<string, DailyTrafficRecord>()
    history.forEach((r) => byDate.set(r.date, r))

    // Today's total for active dimension
    const todayStats = getRecordTrafficForDim(byDate.get(todayKey), effectiveDim, proxyOnly)
    const todaySum = todayStats.up + todayStats.down

    const matchingRecords: DailyTrafficRecord[] = []
    const series: BarBucket[] = []
    let subtitle = ''
    let dense = false

    if (period === '7d') {
      subtitle = `${localDateKey(-6).slice(5)} ~ ${todayKey.slice(5)}`
      for (let offset = -6; offset <= 0; offset++) {
        const key = localDateKey(offset)
        const rec = byDate.get(key)
        if (rec) matchingRecords.push(rec)
        const { up, down } = getRecordTrafficForDim(rec, effectiveDim, proxyOnly)
        series.push({
          key,
          label: offset === 0 ? '今天' : key.slice(5),
          tooltipTitle: key,
          isCurrent: offset === 0,
          upload: up,
          download: down,
          total: up + down,
          showAxisLabel: true,
        })
      }
    } else if (period === 'this_month' || period === 'last_month') {
      dense = true
      const targetYear = period === 'this_month' ? curYear : curMonth === 0 ? curYear - 1 : curYear
      const targetMonth = period === 'this_month' ? curMonth : curMonth === 0 ? 11 : curMonth - 1
      const totalDays = daysInMonth(targetYear, targetMonth)
      subtitle = `${targetYear}年${targetMonth + 1}月`

      for (let day = 1; day <= totalDays; day++) {
        const key = `${targetYear}-${pad2(targetMonth + 1)}-${pad2(day)}`
        const rec = byDate.get(key)
        if (rec) matchingRecords.push(rec)
        const { up, down } = getRecordTrafficForDim(rec, effectiveDim, proxyOnly)
        const isTick = day === 1 || day % 5 === 0 || day === totalDays
        series.push({
          key,
          label: `${day}`,
          tooltipTitle: key,
          isCurrent: key === todayKey,
          upload: up,
          download: down,
          total: up + down,
          showAxisLabel: isTick || key === todayKey,
        })
      }
    } else if (period === 'this_quarter' || period === 'last_quarter') {
      const targetYear =
        period === 'this_quarter' ? curYear : curQuarter === 0 ? curYear - 1 : curYear
      const targetQuarter =
        period === 'this_quarter' ? curQuarter : curQuarter === 0 ? 3 : curQuarter - 1
      const startMonth = targetQuarter * 3 // 0, 3, 6, 9
      subtitle = `${targetYear}年 Q${targetQuarter + 1}（${startMonth + 1}月~${startMonth + 3}月）`

      for (let m = startMonth; m < startMonth + 3; m++) {
        const prefix = `${targetYear}-${pad2(m + 1)}`
        let up = 0
        let down = 0
        history.forEach((rec) => {
          if (rec.date.startsWith(prefix)) {
            matchingRecords.push(rec)
            const t = getRecordTrafficForDim(rec, effectiveDim, proxyOnly)
            up += t.up
            down += t.down
          }
        })
        series.push({
          key: prefix,
          label: `${m + 1}月`,
          tooltipTitle: `${targetYear}年${m + 1}月`,
          isCurrent: prefix === curMonthPrefix,
          upload: up,
          download: down,
          total: up + down,
          showAxisLabel: true,
        })
      }
    } else {
      // this_year: 12 monthly buckets
      subtitle = `${curYear}年 全年`
      for (let m = 0; m < 12; m++) {
        const prefix = `${curYear}-${pad2(m + 1)}`
        let up = 0
        let down = 0
        history.forEach((rec) => {
          if (rec.date.startsWith(prefix)) {
            matchingRecords.push(rec)
            const t = getRecordTrafficForDim(rec, effectiveDim, proxyOnly)
            up += t.up
            down += t.down
          }
        })
        series.push({
          key: prefix,
          label: `${m + 1}月`,
          tooltipTitle: `${curYear}年${m + 1}月`,
          isCurrent: prefix === curMonthPrefix,
          upload: up,
          download: down,
          total: up + down,
          showAxisLabel: true,
        })
      }
    }

    const pUpload = series.reduce((acc, b) => acc + b.upload, 0)
    const pDownload = series.reduce((acc, b) => acc + b.download, 0)

    // Aggregate per-group distribution over the selected period
    const groupTotals = new Map<string, { name: string; total: number }>()
    matchingRecords.forEach((rec) => {
      if (!rec.byGroup) return
      Object.entries(rec.byGroup).forEach(([id, b]) => {
        const bytes = proxyOnly ? (b.detailBytes ? b.proxy : undefined) : b
        const t = bytes ? bytes.upload + bytes.download : 0
        if (t <= 0) return
        const resolvedName = subNameMap.get(id) || b.groupName || (id === 'ungrouped' ? '未分组节点' : id)
        const existing = groupTotals.get(id)
        if (existing) {
          existing.total += t
          existing.name = resolvedName
        } else {
          groupTotals.set(id, { name: resolvedName, total: t })
        }
      })
    })
    const breakdown = Array.from(groupTotals.entries())
      .map(([id, v]) => ({ id, name: v.name, total: v.total }))
      .sort((a, b) => b.total - a.total)

    const pLabel = PERIOD_OPTIONS.find((o) => o.id === period)?.label ?? '所选时段'

    let fullTotal = 0
    let covered = 0
    for (const rec of matchingRecords) {
      const b = bucketFor(rec, effectiveDim)
      if (!b) continue
      fullTotal += b.upload + b.download
      if (b.proxy) covered += b.detailBytes ?? 0
    }
    const today = bucketFor(byDate.get(todayKey), effectiveDim)
    const todayUnavailable = !!today && today.upload + today.download > 0 && (!today.proxy || !today.detailBytes)
    return {
      fullTotal,
      partial: covered < fullTotal,
      unavailable: fullTotal > 0 && !covered,
      todayUnavailable,
      todayPartial: !!today && (today.detailBytes ?? 0) < today.upload + today.download,
      bars: series,
      periodLabel: pLabel,
      periodSubtitle: subtitle,
      periodUpload: pUpload,
      periodDownload: pDownload,
      todayTotal: todaySum,
      groupBreakdown: breakdown,
      isDenseDaily: dense,
    }
  }, [history, period, effectiveDim, subNameMap, proxyOnly])

  const periodTotal = periodUpload + periodDownload
  const maxBarTotal = Math.max(1024 * 1024, ...bars.map((b) => b.total))

  const handleRefreshClick = async () => {
    setRefreshing(true)
    try {
      await onRefreshHistory()
    } finally {
      setTimeout(() => setRefreshing(false), 300)
    }
  }

  const activeGroupOption =
    effectiveDim === 'all' ? null : groupOptions.find((g) => g.id === effectiveDim) ?? null

  const handleConfirmClear = async () => {
    if (!clearTarget) return
    setClearing(true)
    try {
      if (clearTarget.kind === 'all') {
        if (!await onResetHistory()) return
        setDimension('all')
      } else {
        if (!await onResetGroupHistory(clearTarget.id, clearTarget.name)) return
        if (dimension === clearTarget.id && !subNameMap.has(clearTarget.id)) {
          setDimension('all')
        }
      }
      setClearTarget(null)
    } finally {
      setClearing(false)
    }
  }

  return (
    <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800/90 dark:bg-slate-900/60 dark:shadow-none">
      {/* Header Row: Title + Local Persistence Hint + Separate Refresh & Clear Actions */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <BarChart3 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
          <span className="text-sm font-semibold text-slate-900 dark:text-slate-100">
            流量使用统计
          </span>
          <TrafficInfo partial={partial || todayPartial} ranks={ranksIncomplete} />
          <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[11px] text-slate-500 dark:bg-slate-800 dark:text-slate-400">
            {periodSubtitle}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="统计范围" className="flex rounded-xl border border-slate-200 bg-slate-50 p-1 dark:border-slate-700 dark:bg-slate-950">
            {[true, false].map(proxy => <button type="button" key={String(proxy)} aria-pressed={proxyOnly === proxy}
              onClick={() => changeScope(proxy)}
              className="rounded-lg px-4 py-1.5 text-sm font-medium text-slate-600 aria-pressed:bg-[var(--eb-accent)] aria-pressed:text-white dark:text-slate-300 dark:aria-pressed:text-slate-950">
              {proxy ? '仅代理' : '全部流量'}
            </button>)}
          </div>
          <button
            type="button"
            disabled={refreshing}
            onClick={() => void handleRefreshClick()}
            title="立即刷新本地保存的流量统计数据（不会清空任何记录）"
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium text-slate-600 transition hover:border-emerald-500/50 hover:text-emerald-700 disabled:opacity-60 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-300 dark:hover:text-emerald-300"
          >
            <RefreshCw className={`h-3 w-3 ${refreshing ? 'animate-spin text-emerald-500' : ''}`} />
            刷新
          </button>

          {activeGroupOption && groupIdsWithTraffic.has(activeGroupOption.id) && (
            <button
              type="button"
              onClick={() =>
                setClearTarget({
                  kind: 'group',
                  id: activeGroupOption.id,
                  name: activeGroupOption.name,
                })
              }
              title={`单独清空分组「${activeGroupOption.name}」的流量统计`}
              className="inline-flex items-center gap-1 rounded-lg border border-amber-300/80 bg-amber-50/80 px-2.5 py-1 text-xs font-medium text-amber-700 transition hover:bg-amber-100 dark:border-amber-500/35 dark:bg-amber-500/10 dark:text-amber-300 dark:hover:bg-amber-500/20"
            >
              <Trash2 className="h-3 w-3" />
              清空本组
            </button>
          )}

          {history.length > 0 && (
            <button
              type="button"
              onClick={() => setClearTarget({ kind: 'all' })}
              title="清空本地保存的全部历史流量统计"
              className="inline-flex items-center gap-1 rounded-lg border border-rose-200/80 bg-rose-50/70 px-2.5 py-1 text-xs font-medium text-rose-600 transition hover:bg-rose-100 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-300 dark:hover:bg-rose-500/20"
            >
              <Trash2 className="h-3 w-3" />
              清空全部
            </button>
          )}
        </div>
      </div>

      {/* Period Selector + Group Dimension Filter */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-slate-100 pb-3 dark:border-slate-800/80">
        {/* Time Period Switcher */}
        <div className="flex flex-wrap items-center gap-1">
          <Calendar className="mr-1 h-3.5 w-3.5 text-slate-400" />
          {PERIOD_OPTIONS.map((opt) => {
            const active = period === opt.id
            return (
              <button
                key={opt.id}
                type="button"
                onClick={() => setPeriod(opt.id)}
                className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                  active
                    ? 'eb-selected'
                    : 'bg-slate-100/80 text-slate-600 hover:bg-slate-200/80 hover:text-slate-900 dark:bg-slate-800/70 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100'
                }`}
              >
                {opt.label}
              </button>
            )
          })}
        </div>

        {/* Group Dimension Switcher */}
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setDimension('all')}
            className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition ${
              effectiveDim === 'all'
                ? 'eb-selected'
                : 'border-slate-200 bg-slate-50 text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-400 dark:hover:text-slate-100'
            }`}
          >
            全部维度
          </button>
          {groupOptions.map((g) => {
            const hasTraffic = groupIdsWithTraffic.has(g.id)
            return (
              <div
                key={g.id}
                onClick={() => setDimension(g.id)}
                className={`group inline-flex cursor-pointer items-center gap-1 rounded-lg border px-2.5 py-1 text-xs font-medium transition ${
                  effectiveDim === g.id
                    ? 'eb-selected'
                    : 'border-slate-200 bg-slate-50 text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-400 dark:hover:text-slate-100'
                }`}
              >
                <Folder className="h-3 w-3 opacity-75" />
                <span>{g.name}</span>
                {hasTraffic && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation()
                      setClearTarget({ kind: 'group', id: g.id, name: g.name })
                    }}
                    title={`删除分组「${g.name}」的流量统计`}
                    className="ml-0.5 rounded p-0.5 text-slate-400 transition hover:bg-rose-100 hover:text-rose-600 dark:hover:bg-rose-500/20 dark:hover:text-rose-300"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </div>
            )
          })}
        </div>
      </div>

      {/* Summary KPI Row */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4" aria-label="流量汇总">
        <div className="rounded-xl bg-[var(--eb-card)] px-3.5 py-2.5">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">{periodLabel}合计</div>
          <div className="mt-0.5 font-mono text-lg font-semibold text-slate-900 dark:text-slate-100">
            {proxyOnly && unavailable ? '—' : formatBytes(periodTotal)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">{periodLabel}下载</div>
          <div className="mt-0.5 font-mono text-lg font-semibold text-emerald-600 dark:text-emerald-400">
            {proxyOnly && unavailable ? '—' : formatBytes(periodDownload)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">{periodLabel}上传</div>
          <div className="mt-0.5 font-mono text-lg font-semibold text-sky-600 dark:text-sky-400">
            {proxyOnly && unavailable ? '—' : formatBytes(periodUpload)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">今日合计</div>
          <div className="mt-0.5 font-mono text-lg font-semibold text-slate-900 dark:text-slate-100">
            {proxyOnly && todayUnavailable ? '—' : formatBytes(todayTotal)}
          </div>
        </div>
      </div>

      {/* Adaptive Stacked Bar Chart */}
      <div key={period + effectiveDim} className="eb-enter space-y-1.5">
        <div
          className={`flex items-end pt-2 ${
            isDenseDaily ? 'gap-1' : bars.length <= 3 ? 'justify-around gap-6 px-6' : 'gap-2'
          }`}
        >
          {bars.map((b) => {
            const totalPct =
              b.total > 0 ? Math.max(8, Math.round((b.total / maxBarTotal) * 100)) : 4
            const downShare = b.total > 0 ? (b.download / b.total) * 100 : 100
            const upShare = 100 - downShare

            return (
              <div
                key={b.key}
                title={`${b.tooltipTitle}\n合计：${formatBytes(b.total)}\n下载：${formatBytes(b.download)}\n上传：${formatBytes(b.upload)}`}
                className="group flex min-w-0 flex-1 flex-col items-center gap-1.5"
              >
                {!isDenseDaily && (
                  <div className="h-4 truncate font-mono text-[10px] text-slate-500 opacity-85 transition group-hover:font-semibold group-hover:text-slate-900 dark:text-slate-400 dark:group-hover:text-slate-100">
                    {b.total > 0 ? formatBytes(b.total) : '0 B'}
                  </div>
                )}

                <div
                  className={`flex h-24 w-full items-end rounded-lg bg-slate-100/90 dark:bg-slate-950/80 ${
                    isDenseDaily
                      ? 'max-w-[20px] p-0.5'
                      : bars.length <= 3
                        ? 'max-w-[56px] p-1'
                        : 'max-w-[38px] p-1'
                  }`}
                >
                  <div
                    style={{ height: `${totalPct}%` }}
                    className="flex w-full flex-col overflow-hidden rounded-sm transition-all duration-300"
                  >
                    {b.total > 0 ? (
                      <>
                        <div
                          style={{ height: `${upShare}%` }}
                          className="w-full bg-sky-400/90 dark:bg-sky-400"
                        />
                        <div
                          style={{ height: `${downShare}%` }}
                          className="w-full bg-emerald-500 dark:bg-emerald-400"
                        />
                      </>
                    ) : (
                      <div className="h-full w-full bg-slate-200 dark:bg-slate-800" />
                    )}
                  </div>
                </div>

                <div
                  className={`h-4 text-[10px] sm:text-[11px] ${
                    b.isCurrent
                      ? 'font-semibold text-emerald-600 dark:text-emerald-400'
                      : 'text-slate-500 dark:text-slate-400'
                  }`}
                >
                  {b.showAxisLabel ? b.label : ''}
                </div>
              </div>
            )
          })}
        </div>

        <div className="flex items-center justify-between text-[11px] text-slate-400">
          <span>悬停柱状图可查看精确上传/下载明细</span>
          <span className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-emerald-500" />
              下载
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-sky-400" />
              上传
            </span>
          </span>
        </div>
      </div>

      {/* Period Group Distribution Breakdown (when viewing All dimension) */}
      {effectiveDim === 'all' && groupBreakdown.length > 0 && periodTotal > 0 && (
        <div className="space-y-2 border-t border-slate-100 pt-3 dark:border-slate-800/80">
          <div className="text-xs font-medium text-slate-600 dark:text-slate-400">
            {periodLabel}各分组流量占比
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {groupBreakdown.map((g) => {
              const pct = Math.max(1, Math.round((g.total / periodTotal) * 100))
              return (
                <div
                  key={g.id}
                  onClick={() => setDimension(g.id)}
                  className="group flex cursor-pointer flex-col gap-1 rounded-xl border border-slate-100 bg-slate-50/70 px-3 py-2 text-left transition hover:border-emerald-500/40 dark:border-slate-800/80 dark:bg-slate-950/50"
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="flex min-w-0 items-center gap-1.5 font-medium text-slate-800 dark:text-slate-200">
                      <Folder className="h-3 w-3 shrink-0 text-emerald-500" />
                      <span className="truncate">{g.name}</span>
                    </span>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <span className="font-mono text-slate-600 dark:text-slate-300">
                        {formatBytes(g.total)} ({pct}%)
                      </span>
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation()
                          setClearTarget({ kind: 'group', id: g.id, name: g.name })
                        }}
                        title={`单独删除分组「${g.name}」的流量统计`}
                        className="rounded p-1 text-slate-400 transition hover:bg-rose-100 hover:text-rose-600 dark:hover:bg-rose-500/20 dark:hover:text-rose-300"
                      >
                        <Trash2 className="h-3 w-3" />
                      </button>
                    </div>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                    <div
                      style={{ width: `${pct}%` }}
                      className="h-full rounded-full bg-gradient-to-r from-emerald-500 to-sky-400"
                    />
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}

      <TrafficDestinations key={period + ':' + effectiveDim} period={period} group={effectiveDim} history={history} total={fullTotal} proxyOnly={proxyOnly} onIncomplete={setRanksIncomplete} />

      {/* Confirmation Modal for Clearing All or Single Group Traffic History */}
      {clearTarget && (
        <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80">
          <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-5 shadow-2xl dark:border-slate-800 dark:bg-slate-900">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-400">
                  <AlertTriangle className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                    {clearTarget.kind === 'group'
                      ? `确认删除分组「${clearTarget.name}」的流量统计？`
                      : '确认清空所有流量统计数据？'}
                  </h3>
                  <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                    此操作无法撤销
                  </p>
                </div>
              </div>
              <button
                type="button"
                disabled={clearing}
                data-dismiss onClick={() => setClearTarget(null)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <p className="mt-3 rounded-xl border border-rose-200/70 bg-rose-50/60 p-3 text-xs leading-relaxed text-rose-700 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200">
              {clearTarget.kind === 'group'
                ? `删除后将仅清空分组「${clearTarget.name}」在本地保存的全部历史流量记录，并同步从总流量中扣除；其他分组的数据不受影响，也不会删除分组本身及节点。`
                : '清空后将永久删除本地保存的全部历史流量统计记录（包含近 7 天、本月、上个月、季度及年度数据与各分组明细）。若仅需更新当前数值，请点击「刷新」按钮即可。'}
            </p>

            <div className="mt-5 flex items-center justify-end gap-2.5">
              <button
                type="button"
                disabled={clearing}
                data-dismiss onClick={() => setClearTarget(null)}
                className="rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
              >
                取消
              </button>
              <button
                type="button"
                disabled={clearing}
                onClick={() => void handleConfirmClear()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-600 disabled:opacity-50"
              >
                <Trash2 className="h-3.5 w-3.5" />
                {clearing
                  ? '正在清空...'
                  : clearTarget.kind === 'group'
                    ? '确认删除该分组统计'
                    : '确认清空全部'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
