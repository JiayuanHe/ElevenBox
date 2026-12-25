import { TrafficDestinations } from './TrafficDestinations'
import { useMemo, useState } from 'react'
import {
  AlertTriangle,
  ArrowLeft,
  Folder,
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
  onBack?: () => void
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
  return (
    <div
      className="relative inline-flex"
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
      onBlur={() => setOpen(false)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false)
      }}
    >
      <button
        type="button"
        aria-label="流量统计说明"
        aria-expanded={open}
        aria-describedby={open ? 'traffic-help' : undefined}
        onFocus={(e) => {
          if (e.target.matches(':focus-visible')) setOpen(true)
        }}
        onClick={() => setOpen((v) => !v)}
        className="flex size-[18px] items-center justify-center rounded-full border text-[11px] font-bold transition"
        style={{
          borderColor: 'var(--eb-border-strong)',
          background: 'var(--eb-surface)',
          color: 'var(--eb-ink-sub)',
        }}
      >
        ?
      </button>
      {open && (
        <div
          id="traffic-help"
          role="tooltip"
          className="absolute left-0 top-full z-30 mt-1.5 w-72 rounded-xl border p-3 text-xs leading-5 shadow-xl"
          style={{
            background: 'var(--eb-surface)',
            borderColor: 'var(--eb-border-strong)',
            color: 'var(--eb-ink-sub)',
          }}
        >
          仅统计经过 sing-box 内核的流量，统计结果不等同于套餐账单。未归属流量不计入代理。
          {partial && <p className="mt-1">部分历史仅有总量，代理统计与流量去向只包含有明细的记录。</p>}
          {ranks && <p className="mt-1">所选时段缺少部分代理榜明细，应用和域名的代理排行仅统计升级后采集的数据。</p>}
        </div>
      )}
    </div>
  )
}

export function DailyTrafficCard({
  history,
  subscriptions,
  onRefreshHistory,
  onResetHistory,
  onResetGroupHistory,
  onBack,
}: Props) {
  const [proxyOnly, setProxyOnly] = useState(() => {
    try {
      return localStorage.getItem(scopeKey) !== 'all'
    } catch {
      return true
    }
  })
  const [ranksIncomplete, setRanksIncomplete] = useState(false)
  function changeScope(proxy: boolean) {
    setProxyOnly(proxy)
    try {
      localStorage.setItem(scopeKey, proxy ? 'proxy' : 'all')
    } catch {
      /* Session only */
    }
  }
  const [period, setPeriod] = useState<TrafficPeriod>('this_month')
  const [dimension, setDimension] = useState<string>('all')
  const [refreshing, setRefreshing] = useState(false)
  const [clearTarget, setClearTarget] = useState<ClearTarget>(null)
  const [clearing, setClearing] = useState(false)
  const [hoveredKey, setHoveredKey] = useState<string | null>(null)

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
        if (b.upload > 0 || b.download > 0) set.add(id)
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
    fullTotal,
    partial,
    unavailable,
    todayUnavailable,
    todayPartial,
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
    const curMonth = now.getMonth()
    const curQuarter = Math.floor(curMonth / 3)
    const todayKey = formatDateKey(now)
    const curMonthPrefix = `${curYear}-${pad2(curMonth + 1)}`

    const byDate = new Map<string, DailyTrafficRecord>()
    history.forEach((r) => byDate.set(r.date, r))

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
          label: offset === 0 ? '今日' : key.slice(5),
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
      const startMonth = targetQuarter * 3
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
        if (!(await onResetHistory())) return
        setDimension('all')
      } else {
        if (!(await onResetGroupHistory(clearTarget.id, clearTarget.name))) return
        if (dimension === clearTarget.id && !subNameMap.has(clearTarget.id)) {
          setDimension('all')
        }
      }
      setClearTarget(null)
    } finally {
      setClearing(false)
    }
  }

  const isMonthly = period === 'this_quarter' || period === 'last_quarter' || period === 'this_year'

  return (
    <div className="eb-enter flex flex-col gap-3.5">
      {/* Header Row */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <h2 className="text-[18px] font-bold tracking-tight" style={{ color: 'var(--eb-ink)' }}>
            流量使用统计
          </h2>
          <TrafficInfo partial={partial || todayPartial} ranks={ranksIncomplete} />
          <span
            className="rounded-md px-2 py-0.5 text-[11px] font-medium"
            style={{ background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }}
          >
            {periodSubtitle}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="统计范围" className="eb-seg">
            {[true, false].map((proxy) => (
              <button
                type="button"
                key={String(proxy)}
                aria-pressed={proxyOnly === proxy}
                onClick={() => changeScope(proxy)}
              >
                {proxy ? '仅代理' : '全部流量'}
              </button>
            ))}
          </div>

          <button
            type="button"
            disabled={refreshing}
            onClick={() => void handleRefreshClick()}
            title="立即刷新本地保存的流量统计数据"
            className="eb-btn-ghost"
          >
            <RefreshCw className={`h-3 w-3 ${refreshing ? 'animate-spin' : ''}`} />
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
              className="eb-btn-ghost"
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
              className="eb-btn-danger"
              style={{ padding: '5px 11px' }}
            >
              <Trash2 className="h-3 w-3" />
              清空全部
            </button>
          )}

          {onBack && (
            <button type="button" onClick={onBack} className="eb-btn-ghost">
              <ArrowLeft className="h-3.5 w-3.5" />
              返回总览
            </button>
          )}
        </div>
      </div>

      {/* Period & Group Filter Strip */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="eb-seg flex-wrap" role="group" aria-label="统计周期">
          {PERIOD_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              aria-pressed={period === opt.id}
              onClick={() => setPeriod(opt.id)}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setDimension('all')}
            aria-pressed={effectiveDim === 'all'}
            className={`rounded-full border px-3 py-1 text-xs font-medium transition ${
              effectiveDim === 'all' ? 'eb-selected' : ''
            }`}
            style={
              effectiveDim === 'all'
                ? undefined
                : {
                    background: 'var(--eb-surface-2)',
                    borderColor: 'var(--eb-border)',
                    color: 'var(--eb-ink-sub)',
                  }
            }
          >
            全部维度
          </button>
          {groupOptions.map((g) => {
            const hasTraffic = groupIdsWithTraffic.has(g.id)
            const active = effectiveDim === g.id
            return (
              <div
                key={g.id}
                onClick={() => setDimension(g.id)}
                className={`group inline-flex cursor-pointer items-center gap-1 rounded-full border px-3 py-1 text-xs font-medium transition ${
                  active ? 'eb-selected' : ''
                }`}
                style={
                  active
                    ? undefined
                    : {
                        background: 'var(--eb-surface-2)',
                        borderColor: 'var(--eb-border)',
                        color: 'var(--eb-ink-sub)',
                      }
                }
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
                    className="ml-0.5 rounded-full p-0.5 opacity-65 transition hover:opacity-100"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </div>
            )
          })}
        </div>
      </div>

      {/* 4 KPI Summary Tiles */}
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4" aria-label="流量汇总">
        <div className="eb-card" style={{ padding: '12px 15px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            {periodLabel}合计
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
            {proxyOnly && unavailable ? '—' : formatBytes(periodTotal)}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '12px 15px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            {periodLabel}下载
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums eb-down">
            {proxyOnly && unavailable ? '—' : formatBytes(periodDownload)}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '12px 15px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            {periodLabel}上传
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums eb-up">
            {proxyOnly && unavailable ? '—' : formatBytes(periodUpload)}
          </div>
        </div>
        <div className="eb-card" style={{ padding: '12px 15px' }}>
          <div className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
            今日合计
          </div>
          <div className="mt-0.5 font-mono text-[18px] font-bold tabular-nums" style={{ color: 'var(--eb-ink)' }}>
            {proxyOnly && todayUnavailable ? '—' : formatBytes(todayTotal)}
          </div>
        </div>
      </div>

      {/* Stacked Trend Bar Chart + Group Distribution */}
      <div key={period + effectiveDim} className="eb-card eb-enter flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
              {isMonthly ? `月度流量分析（${periodLabel}）` : `每日流量分析（${periodLabel}）`}
            </span>
            <span className="text-[11.5px]" style={{ color: 'var(--eb-ink-muted)' }}>
              悬停柱条查看下载 / 上传明细
            </span>
          </div>
          <div className="flex items-center gap-3.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
            <span className="inline-flex items-center gap-1.5">
              <i className="inline-block size-2 rounded-[2px]" style={{ background: 'var(--eb-down)' }} />
              下载
            </span>
            <span className="inline-flex items-center gap-1.5">
              <i className="inline-block size-2 rounded-[2px]" style={{ background: 'var(--eb-up)', opacity: 0.65 }} />
              上传
            </span>
          </div>
        </div>

        <div
          className={`flex h-[132px] items-end border-b pb-1 pt-5 ${
            isDenseDaily ? 'gap-1' : bars.length <= 3 ? 'justify-around gap-8 px-10' : 'gap-2.5'
          }`}
          style={{ borderColor: 'var(--eb-border)' }}
        >
          {bars.map((b) => {
            const totalPct = b.total > 0 ? Math.max(8, Math.round((b.total / maxBarTotal) * 100)) : 4
            const downShare = b.total > 0 ? (b.download / b.total) * 100 : 100
            const upShare = 100 - downShare
            const isHovered = hoveredKey === b.key

            return (
              <div
                key={b.key}
                onMouseEnter={() => setHoveredKey(b.key)}
                onMouseLeave={() => setHoveredKey((prev) => (prev === b.key ? null : prev))}
                title={`${b.tooltipTitle}\n合计：${formatBytes(b.total)}\n下载：${formatBytes(b.download)}\n上传：${formatBytes(b.upload)}`}
                className="relative flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1.5"
              >
                {isHovered && (
                  <div
                    className="pointer-events-none absolute -top-2 left-1/2 z-20 -translate-x-1/2 -translate-y-full whitespace-nowrap rounded-lg px-2.5 py-1 font-mono text-[11px] font-medium shadow-lg"
                    style={{ background: 'var(--eb-act-bg)', color: 'var(--eb-act-ink)' }}
                  >
                    {b.tooltipTitle} · ↓ {formatBytes(b.download)} / ↑ {formatBytes(b.upload)}
                  </div>
                )}

                <div
                  className={`flex w-full flex-1 items-end justify-center ${
                    isDenseDaily
                      ? 'max-w-[18px]'
                      : bars.length <= 3
                        ? 'max-w-[44px]'
                        : 'max-w-[28px]'
                  }`}
                >
                  <div
                    style={{
                      height: `${totalPct}%`,
                      background: 'var(--eb-surface-3)',
                    }}
                    className="flex w-full flex-col justify-end overflow-hidden rounded-t-[5px] rounded-b-[2px] transition-transform duration-150"
                  >
                    {b.total > 0 ? (
                      <>
                        <div
                          style={{ height: `${upShare}%`, background: 'var(--eb-up)', opacity: 0.55 }}
                          className="w-full"
                        />
                        <div
                          style={{
                            height: `${downShare}%`,
                            background: 'var(--eb-down)',
                            opacity: b.isCurrent ? 1 : 0.86,
                          }}
                          className="w-full"
                        />
                      </>
                    ) : (
                      <div className="h-full w-full" style={{ background: 'var(--eb-surface-3)' }} />
                    )}
                  </div>
                </div>

                <div
                  className="h-4 font-mono text-[10.5px] whitespace-nowrap"
                  style={{
                    color: b.isCurrent ? 'var(--eb-ink)' : 'var(--eb-ink-muted)',
                    fontWeight: b.isCurrent ? 700 : 400,
                  }}
                >
                  {b.showAxisLabel ? b.label : ''}
                </div>
              </div>
            )
          })}
        </div>

        {/* Group Distribution Bars */}
        {effectiveDim === 'all' && groupBreakdown.length > 0 && periodTotal > 0 && (
          <div className="grid grid-cols-1 gap-2.5 pt-1 sm:grid-cols-2">
            {groupBreakdown.map((g) => {
              const pct = Math.max(1, Math.round((g.total / periodTotal) * 100))
              return (
                <div
                  key={g.id}
                  onClick={() => setDimension(g.id)}
                  className="flex cursor-pointer flex-col gap-1.5 rounded-[10px] border px-3 py-2.5 text-xs transition hover:border-[var(--eb-border-strong)] hover:bg-[var(--eb-surface-hover)]"
                  style={{
                    background: 'var(--eb-surface)',
                    borderColor: 'var(--eb-border)',
                  }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="flex min-w-0 items-center gap-1.5 font-semibold" style={{ color: 'var(--eb-ink)' }}>
                      <Folder className="h-3 w-3 shrink-0 opacity-65" />
                      <span className="truncate">{g.name}</span>
                    </span>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <span className="font-mono text-[11.5px] tabular-nums" style={{ color: 'var(--eb-ink-sub)' }}>
                        {formatBytes(g.total)} · {pct}%
                      </span>
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation()
                          setClearTarget({ kind: 'group', id: g.id, name: g.name })
                        }}
                        title={`单独删除分组「${g.name}」的流量统计`}
                        className="rounded p-0.5 opacity-60 transition hover:opacity-100"
                        style={{ color: 'var(--eb-ink-sub)' }}
                      >
                        <Trash2 className="h-3 w-3" />
                      </button>
                    </div>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ background: 'var(--eb-surface-3)' }}>
                    <div
                      style={{ width: `${pct}%`, background: 'var(--eb-down)', opacity: 0.85 }}
                      className="h-full rounded-full"
                    />
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* Bottom Split: Destinations Donut + Top 10 */}
      <TrafficDestinations
        key={period + ':' + effectiveDim}
        period={period}
        group={effectiveDim}
        history={history}
        total={fullTotal}
        proxyOnly={proxyOnly}
        partial={partial || todayPartial}
        onIncomplete={setRanksIncomplete}
      />

      {/* Confirmation Modal */}
      {clearTarget && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            className="w-full max-w-md rounded-2xl border p-5 shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <div
                  className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl"
                  style={{ background: 'var(--eb-danger-soft)', color: 'var(--eb-danger-ink, var(--eb-danger))' }}
                >
                  <AlertTriangle className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="text-sm font-semibold" style={{ color: 'var(--eb-ink)' }}>
                    {clearTarget.kind === 'group'
                      ? `确认删除分组「${clearTarget.name}」的流量统计？`
                      : '确认清空所有流量统计数据？'}
                  </h3>
                  <p className="mt-0.5 text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
                    此操作无法撤销
                  </p>
                </div>
              </div>
              <button
                type="button"
                disabled={clearing}
                data-dismiss
                onClick={() => setClearTarget(null)}
                className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                style={{ color: 'var(--eb-ink-muted)' }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <p
              className="mt-3 rounded-xl border p-3 text-xs leading-relaxed"
              style={{
                background: 'var(--eb-danger-soft)',
                borderColor: 'color-mix(in srgb, var(--eb-danger) 25%, transparent)',
                color: 'var(--eb-danger-ink, var(--eb-danger))',
              }}
            >
              {clearTarget.kind === 'group'
                ? `删除后将仅清空分组「${clearTarget.name}」在本地保存的全部历史流量记录，并同步从总流量中扣除；其他分组的数据不受影响，也不会删除分组本身及节点。`
                : '清空后将永久删除本地保存的全部历史流量统计记录（包含近 7 天、本月、上个月、季度及年度数据与各分组明细）。若仅需更新当前数值，请点击「刷新」按钮即可。'}
            </p>

            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                type="button"
                disabled={clearing}
                data-dismiss
                onClick={() => setClearTarget(null)}
                className="eb-btn-ghost"
              >
                取消
              </button>
              <button
                type="button"
                disabled={clearing}
                onClick={() => void handleConfirmClear()}
                className="eb-btn-danger"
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
