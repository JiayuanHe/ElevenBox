import { useMemo, useState } from 'react'
import { BarChart3, Folder, RotateCcw } from 'lucide-react'
import type { DailyTrafficRecord, SubscriptionItem } from '../types'
import { formatBytes } from '../lib/format'

interface Props {
  history: DailyTrafficRecord[]
  subscriptions: SubscriptionItem[]
  onResetHistory: () => void
}

function localDateKey(offsetDays: number): string {
  const d = new Date()
  d.setDate(d.getDate() + offsetDays)
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

export function DailyTrafficCard({ history, subscriptions, onResetHistory }: Props) {
  const [dimension, setDimension] = useState<string>('all')

  // Build available group list from both subscriptions and recorded traffic buckets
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

  // Build last 7 days series for selected dimension
  const { days, todayUp, todayDown, weekTotal, todayGroups } = useMemo(() => {
    const byDate = new Map<string, DailyTrafficRecord>()
    history.forEach((r) => byDate.set(r.date, r))

    const todayKey = localDateKey(0)
    const series: {
      date: string
      label: string
      isToday: boolean
      upload: number
      download: number
      total: number
    }[] = []

    let wTotal = 0
    for (let offset = -6; offset <= 0; offset++) {
      const key = localDateKey(offset)
      const rec = byDate.get(key)
      let up = 0
      let down = 0
      if (rec) {
        if (effectiveDim === 'all') {
          up = rec.upload
          down = rec.download
        } else {
          const b = rec.byGroup?.[effectiveDim]
          if (b) {
            up = b.upload
            down = b.download
          }
        }
      }
      const total = up + down
      wTotal += total
      series.push({
        date: key,
        label: offset === 0 ? '今天' : key.slice(5),
        isToday: offset === 0,
        upload: up,
        download: down,
        total,
      })
    }

    const todayItem = series[series.length - 1]
    const todayRec = byDate.get(todayKey)
    const groupBreakdown: { id: string; name: string; total: number }[] = []
    if (todayRec?.byGroup) {
      Object.entries(todayRec.byGroup).forEach(([id, b]) => {
        const t = b.upload + b.download
        if (t > 0) {
          const subName = subscriptions.find((s) => s.id === id)?.name
          groupBreakdown.push({
            id,
            name: subName || b.groupName || '未分组节点',
            total: t,
          })
        }
      })
      groupBreakdown.sort((a, b) => b.total - a.total)
    }

    return {
      days: series,
      todayUp: todayItem?.upload ?? 0,
      todayDown: todayItem?.download ?? 0,
      weekTotal: wTotal,
      todayGroups: groupBreakdown,
    }
  }, [history, effectiveDim, subscriptions])

  const maxDayTotal = Math.max(1024 * 1024, ...days.map((d) => d.total))
  const todayTotal = todayUp + todayDown

  return (
    <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800/90 dark:bg-slate-900/60 dark:shadow-none">
      {/* Header + Dimension Switcher */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <BarChart3 className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
          <span className="text-sm font-semibold text-slate-900 dark:text-slate-100">
            每日流量使用统计
          </span>
          <span className="text-xs text-slate-400">近 7 天</span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            onClick={() => setDimension('all')}
            className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition ${
              effectiveDim === 'all'
                ? 'border-emerald-500/50 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                : 'border-slate-200 bg-slate-50 text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-400 dark:hover:text-slate-100'
            }`}
          >
            全部维度
          </button>
          {groupOptions.map((g) => (
            <button
              key={g.id}
              onClick={() => setDimension(g.id)}
              className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-xs font-medium transition ${
                effectiveDim === g.id
                  ? 'border-emerald-500/50 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'border-slate-200 bg-slate-50 text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-400 dark:hover:text-slate-100'
              }`}
            >
              <Folder className="h-3 w-3 opacity-75" />
              {g.name}
            </button>
          ))}
          {history.length > 0 && (
            <button
              onClick={onResetHistory}
              title="清空历史流量统计"
              className="ml-1 rounded-lg p-1 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      {/* Summary KPI Row */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">今日合计</div>
          <div className="mt-0.5 font-mono text-sm font-semibold text-slate-900 dark:text-slate-100">
            {formatBytes(todayTotal)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">今日下载</div>
          <div className="mt-0.5 font-mono text-sm font-semibold text-emerald-600 dark:text-emerald-400">
            {formatBytes(todayDown)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">今日上传</div>
          <div className="mt-0.5 font-mono text-sm font-semibold text-sky-600 dark:text-sky-400">
            {formatBytes(todayUp)}
          </div>
        </div>
        <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 dark:bg-slate-950/60">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">近 7 天累计</div>
          <div className="mt-0.5 font-mono text-sm font-semibold text-slate-900 dark:text-slate-100">
            {formatBytes(weekTotal)}
          </div>
        </div>
      </div>

      {/* 7-Day Stacked Bar Chart */}
      <div className="grid grid-cols-7 items-end gap-2.5 pt-2">
        {days.map((d) => {
          const totalPct = d.total > 0 ? Math.max(8, Math.round((d.total / maxDayTotal) * 100)) : 4
          const downShare = d.total > 0 ? (d.download / d.total) * 100 : 100
          const upShare = 100 - downShare
          return (
            <div
              key={d.date}
              title={`${d.date}\n合计：${formatBytes(d.total)}\n下载：${formatBytes(d.download)}\n上传：${formatBytes(d.upload)}`}
              className="group flex flex-col items-center gap-1.5"
            >
              <div className="h-4 font-mono text-[10px] text-slate-500 opacity-85 transition group-hover:font-semibold group-hover:text-slate-900 dark:text-slate-400 dark:group-hover:text-slate-100">
                {d.total > 0 ? formatBytes(d.total) : '0 B'}
              </div>
              <div className="flex h-24 w-full max-w-[38px] items-end rounded-lg bg-slate-100/90 p-1 dark:bg-slate-950/80">
                <div
                  style={{ height: `${totalPct}%` }}
                  className="flex w-full flex-col overflow-hidden rounded-md transition-all duration-300"
                >
                  {d.total > 0 ? (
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
                className={`text-[11px] ${
                  d.isToday
                    ? 'font-semibold text-emerald-600 dark:text-emerald-400'
                    : 'text-slate-500 dark:text-slate-400'
                }`}
              >
                {d.label}
              </div>
            </div>
          )
        })}
      </div>

      {/* Today's Group Distribution Breakdown (when viewing All dimension) */}
      {effectiveDim === 'all' && todayGroups.length > 0 && todayTotal > 0 && (
        <div className="space-y-2 border-t border-slate-100 pt-3 dark:border-slate-800/80">
          <div className="text-xs font-medium text-slate-600 dark:text-slate-400">
            今日各分组流量占比
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {todayGroups.map((g) => {
              const pct = Math.max(2, Math.round((g.total / todayTotal) * 100))
              return (
                <button
                  key={g.id}
                  onClick={() => setDimension(g.id)}
                  className="flex flex-col gap-1 rounded-xl border border-slate-100 bg-slate-50/70 px-3 py-2 text-left transition hover:border-emerald-500/40 dark:border-slate-800/80 dark:bg-slate-950/50"
                >
                  <div className="flex items-center justify-between text-xs">
                    <span className="flex items-center gap-1.5 font-medium text-slate-800 dark:text-slate-200">
                      <Folder className="h-3 w-3 text-emerald-500" />
                      {g.name}
                    </span>
                    <span className="font-mono text-slate-600 dark:text-slate-300">
                      {formatBytes(g.total)} ({pct}%)
                    </span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                    <div
                      style={{ width: `${pct}%` }}
                      className="h-full rounded-full bg-gradient-to-r from-emerald-500 to-sky-400"
                    />
                  </div>
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}
