import { useEffect, useRef, useState } from 'react'
import { getWailsApp } from '../lib/bridge'
import { displayError, copyText } from '../lib/safety'
import type { ExitInfo, PendingLink, RuntimeStatus, SchemeStatus, SpeedTask, SpeedProgress } from '../types'

export function ExitCard({ status, auto, visible }: { status: RuntimeStatus; auto: boolean; visible: boolean }) {
  const [info, setInfo] = useState<ExitInfo>()
  const [busy, setBusy] = useState(false)
  const [reveal, setReveal] = useState(false)
  const [copy, setCopy] = useState('')
  const generation = useRef(0)
  const probe = getWailsApp()?.GetExitInfo
  const scheduled = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const key = status.connected && !status.connecting && status.activeMixedPort ? status.activeNodeId : ''
  const request = async (force: boolean) => {
    if (!probe || !key) return
    if (force) clearTimeout(scheduled.current)
    const seq = ++generation.current
    setBusy(true)
    setCopy('')
    try {
      const result = await probe(force)
      if (seq === generation.current && (!result.nodeId || result.nodeId === key)) setInfo(result)
    } catch {
      if (seq === generation.current) setInfo({ status: 'error', viaProxy: false })
    } finally {
      if (seq === generation.current) setBusy(false)
    }
  }
  useEffect(() => {
    setInfo(undefined)
    setBusy(false)
    setReveal(false)
    setCopy('')
    const timer = key && auto && probe ? setTimeout(() => void request(false), 500) : undefined
    scheduled.current = timer
    return () => {
      generation.current++
      clearTimeout(timer)
    }
  }, [key, auto, status.activeMixedPort, probe])
  if (!visible || !key || !probe) return null
  const ip =
    info?.status === 'ok' && info.viaProxy && (!info.nodeId || info.nodeId === key) ? info.ip : undefined
  return (
    <section className="eb-card mt-4 text-xs">
      <div className="flex flex-wrap items-center gap-3">
        <strong style={{ color: 'var(--eb-ink)' }}>当前出口</strong>
        <span style={{ color: 'var(--eb-ink-sub)' }}>
          经当前代理端口 {status.activeMixedPort} 探测
          {status.routingMode === 'direct' && ' · 仅直连模式，出口反映直连线路'}
        </span>
        {busy ? (
          <span className="animate-pulse">正在探测…</span>
        ) : ip ? (
          <>
            <span>
              {info?.countryName || info?.countryCode} {info?.region}
            </span>
            <code className="eb-kbd">{reveal ? ip : '••••••••'}</code>
            <button type="button" className="eb-btn-ghost" onClick={() => setReveal(!reveal)}>
              {reveal ? '遮盖' : '显示 IP'}
            </button>
            <button
              type="button"
              className="eb-btn-ghost"
              onClick={() => void copyText(ip).then(() => setCopy('已复制'), () => setCopy('复制失败'))}
            >
              复制 IP
            </button>
            <span>
              {copy} {info?.provider} · {info?.latencyMs ?? '—'} ms
            </span>
          </>
        ) : (
          <span>
            {info?.status === 'error' ? '出口信息暂不可用' : auto ? '出口信息未知' : '自动探测已关闭'}
          </span>
        )}
        <button
          type="button"
          className="eb-btn-ghost ml-auto"
          disabled={busy}
          onClick={() => void request(true)}
        >
          {info?.status === 'error' ? '重试探测' : '刷新出口'}
        </button>
      </div>
    </section>
  )
}

export function DesktopSettings({
  refresh,
}: {
  auto?: boolean
  update?: (on: boolean) => void
  refresh: () => Promise<void>
}) {
  const app = getWailsApp()
  const [status, setStatus] = useState<SchemeStatus>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let alive = true
    app?.GetSchemeAssociationStatus?.().then(
      (v) => {
        if (alive) setStatus(v)
      },
      () => setError('无法读取协议关联状态'),
    )
    return () => {
      alive = false
    }
  }, [app])

  const toggle = async (on: boolean) => {
    setError('')
    setBusy(true)
    try {
      await app?.SetClashSchemeAssociation?.(on)
      setStatus(await app?.GetSchemeAssociationStatus?.())
      await refresh()
    } catch (err) {
      setError(displayError(err))
    } finally {
      setBusy(false)
    }
  }

  if (!status && !error) return null

  return (
    <section className="eb-set-sec">
      <div className="eb-set-title">
        <span>一键导入协议关联</span>
        {status && (
          <span className="font-mono text-[11.5px] font-normal" style={{ color: 'var(--eb-ink-muted)' }}>
            elevenbox:// {status.elevenboxRegistered ? '已注册' : '未注册'}
          </span>
        )}
      </div>
      {status && (
        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              关联 clash:// 与 clashmeta:// 一键导入链接
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              {status.detail || '仅注册到当前用户；若已有其他处理程序，可在系统默认应用中调整'}
            </div>
          </div>
          <input
            type="checkbox"
            className="eb-switch-input"
            disabled={busy || !status.supported || !app?.SetClashSchemeAssociation}
            checked={status.clashRegistered}
            onChange={(e) => void toggle(e.target.checked)}
          />
        </label>
      )}
      {error && (
        <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
          {error}
        </p>
      )}
    </section>
  )
}

export function PendingImport({ refresh }: { refresh: () => Promise<void> }) {
  const app = getWailsApp()
  const [pending, setPending] = useState<PendingLink | null>(null)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const revision = useRef(0)
  const current = useRef('')

  const load = async () => {
    const seq = ++revision.current
    try {
      const next = await app?.GetPendingDeepLink?.()
      if (seq !== revision.current || next?.pendingId === current.current) return
      current.current = next?.pendingId || ''
      setPending(next ?? null)
      setName(next?.suggestedName || '')
    } catch {
      setMessage('无法读取待导入链接')
    }
  }

  useEffect(() => {
    const off = window.runtime?.EventsOn('deeplink:pending', () => void load())
    void load()
    return () => {
      revision.current++
      off?.()
    }
  }, [app])

  const finish = async (confirm: boolean) => {
    if (!pending || busy) return
    setBusy(true)
    setMessage('')
    try {
      if (confirm) {
        if (!app?.ConfirmPendingDeepLink) throw Error()
        const n = await app.ConfirmPendingDeepLink(pending.pendingId, name.trim())
        await refresh()
        setMessage('已导入 ' + n + ' 个节点')
      } else {
        if (!app?.DismissPendingDeepLink) throw Error()
        await app.DismissPendingDeepLink(pending.pendingId)
      }
    } catch {
      setMessage('未完成导入，请检查链接是否重复、过期或不可用')
    } finally {
      await load()
      setBusy(false)
    }
  }

  return (
    <>
      {pending && (
        <div className="fixed inset-0 z-[80] grid place-items-center bg-black/45 p-6 backdrop-blur-xs">
          <section
            role="dialog"
            aria-modal="true"
            aria-label="确认导入订阅"
            className="w-96 max-w-full space-y-3 break-all rounded-2xl border p-5 text-sm shadow-2xl"
            style={{
              background: 'var(--eb-surface)',
              borderColor: 'var(--eb-border-strong)',
              color: 'var(--eb-ink)',
            }}
          >
            <h2 className="text-base font-bold">确认导入订阅</h2>
            <p className="font-mono text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
              {pending.scheme} · {pending.maskedUrl}
            </p>
            <p className="text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
              仅在信任此来源时确认，确认后才会下载订阅。
            </p>
            <input
              autoFocus
              maxLength={50}
              className="eb-inp w-full"
              aria-label="分组备注"
              placeholder="分组备注（可选）"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                className="eb-btn-ghost"
                data-dismiss
                disabled={busy}
                onClick={() => void finish(false)}
              >
                取消
              </button>
              <button
                type="button"
                className="eb-btn-solid"
                disabled={busy}
                onClick={() => void finish(true)}
              >
                确认导入
              </button>
            </div>
          </section>
        </div>
      )}
      {message && (
        <button
          type="button"
          role="status"
          className="eb-card mb-3 w-full text-left text-xs"
          onClick={() => setMessage('')}
        >
          {message} ×
        </button>
      )}
    </>
  )
}

export function useSpeedProgress(
  refresh: () => Promise<void>,
  testing: boolean,
  foreground: boolean,
) {
  const [task, setTask] = useState<SpeedTask>()
  const [metrics, setMetrics] = useState<Record<string, { latencyMs?: number; speedBps?: number }>>({})
  const [error, setError] = useState('')
  const [cancelling, setCancelling] = useState(false)
  const last = useRef<SpeedTask | undefined>(undefined)

  useEffect(() => {
    let alive = true
    const receive = (next: SpeedTask, running: boolean, progress?: SpeedProgress) => {
      const old = last.current
      if (!alive || !next.taskId || (old && Number(old.taskId) > Number(next.taskId))) return
      if (old?.taskId === next.taskId && (!old.running || old.completed > next.completed)) return
      if (old?.taskId !== next.taskId) {
        setMetrics({})
        setCancelling(false)
        setError('')
      }
      last.current = { ...next, running }
      setTask(last.current)
      if (progress) {
        const { nodeId, latencyMs, speedBps } = progress
        setMetrics((prev) => ({
          ...prev,
          [nodeId]: {
            ...(latencyMs != null && { latencyMs }),
            ...(speedBps != null && { speedBps }),
          },
        }))
      }
      if (!running) {
        setCancelling(false)
        void refresh().then(() => {
          if (last.current?.taskId === next.taskId) setMetrics({})
        })
      }
    }
    const offProgress = window.runtime?.EventsOn<SpeedProgress>('speedtest:progress', (e) =>
      receive(e, true, e),
    )
    const offDone = window.runtime?.EventsOn<SpeedTask>('speedtest:done', (e) => receive(e, false))
    const read = () =>
      getWailsApp()
        ?.GetSpeedTestState?.()
        .then(
          (v) => v.kind && receive({ ...v, kind: v.kind }, !!v.running),
          () => setError('无法读取测速进度'),
        )
    if (foreground) void read()
    const timer = !foreground
      ? undefined
      : setInterval(() => {
          if (testing || last.current?.running) void read()
        }, testing ? 500 : 1500)
    return () => {
      alive = false
      offProgress?.()
      offDone?.()
      clearInterval(timer)
    }
  }, [refresh, testing, foreground])

  const cancel = async () => {
    setCancelling(true)
    try {
      await getWailsApp()?.CancelSpeedTest?.()
    } catch {
      setError('取消测速失败')
      setCancelling(false)
    }
  }

  return { task, metrics, cancel, cancelling, error }
}
