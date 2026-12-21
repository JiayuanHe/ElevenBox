import { useEffect, useRef, useState } from 'react'
import { getWailsApp } from '../lib/bridge'
import { displayError, copyText } from '../lib/safety'
import type { ExitInfo, PendingLink, RuntimeStatus, SchemeStatus, SpeedTask, SpeedProgress } from '../types'

const panel = 'mb-4 space-y-2 rounded-2xl border border-slate-200 bg-white p-4 text-sm dark:border-slate-800 dark:bg-slate-900'
const action = 'rounded-lg bg-slate-100 px-3 py-1.5 text-xs font-medium hover:bg-slate-200 disabled:opacity-50 dark:bg-slate-800 dark:hover:bg-slate-700'

export function ExitCard({ status, auto, visible }: {status: RuntimeStatus; auto: boolean; visible: boolean}) {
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
    return () => { generation.current++; clearTimeout(timer) }
  }, [key, auto, status.activeMixedPort, probe])
  if (!visible || !key || !probe) return null
  const ip = info?.status === 'ok' && info.viaProxy && (!info.nodeId || info.nodeId === key) ? info.ip : undefined
  return <section className={panel + ' mt-6'}>
    <div className="flex flex-wrap items-center gap-3">
      <strong>当前出口</strong>
      <span className="text-xs text-slate-500">经当前代理端口 {status.activeMixedPort} 探测{status.routingMode === 'direct' && ' · 仅直连模式，出口反映直连线路'}</span>
      {busy ? <span className="animate-pulse">正在探测…</span> : ip ? <>
        <span>{info?.countryName || info?.countryCode} {info?.region}</span>
        <code>{reveal ? ip : '••••••••'}</code>
        <button className={action} onClick={() => setReveal(!reveal)}>{reveal ? '遮盖' : '显示 IP'}</button>
        <button className={action} onClick={() => void copyText(ip).then(() => setCopy('已复制'), () => setCopy('复制失败'))}>复制 IP</button>
        <span className="text-xs">{copy} {info?.provider} · {info?.latencyMs ?? '—'} ms</span>
      </> : <span>{info?.status === 'error' ? '出口信息暂不可用' : auto ? '出口信息未知' : '自动探测已关闭'}</span>}
      <button className={action + ' ml-auto'} disabled={busy} onClick={() => void request(true)}>{info?.status === 'error' ? '重试探测' : '刷新出口'}</button>
    </div>
  </section>
}

export function DesktopSettings({ auto, update, refresh }: {auto: boolean; update: (on: boolean) => void; refresh: () => Promise<void>}) {
  const app = getWailsApp()
  const [status, setStatus] = useState<SchemeStatus>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    let alive = true
    app?.GetSchemeAssociationStatus?.().then(v => { if (alive) setStatus(v) }, () => setError('无法读取协议关联状态'))
    return () => { alive = false }
  }, [app])
  const toggle = async (on: boolean) => {
    setError('')
    setBusy(true)
    try {
      await app?.SetClashSchemeAssociation?.(on)
      setStatus(await app?.GetSchemeAssociationStatus?.())
      await refresh()
    } catch (err) { setError(displayError(err)) }
    finally { setBusy(false) }
  }
  if (!app?.GetExitInfo && !app?.GetSchemeAssociationStatus) return null
  return <section className={panel}>
    {app.GetExitInfo && <>
      <label className="flex gap-2"><input type="checkbox" checked={auto} onChange={e => update(e.target.checked)} />自动探测出口 IP</label>
      <p className="text-xs text-slate-500">开启后仅在已连接时经当前代理向第三方探测服务查询出口地区与 IP（ipwho.is / ipapi.co）。</p>
    </>}
    {status && <>
      <p>一键导入 · elevenbox:// {status.elevenboxRegistered ? '已注册' : '未注册'}</p>
      <label className="flex gap-2"><input type="checkbox" disabled={busy || !status.supported || !app.SetClashSchemeAssociation} checked={status.clashRegistered} onChange={e => void toggle(e.target.checked)} />关联 clash:// 与 clashmeta:// 一键导入链接</label>
      <p className="text-xs text-slate-500">{status.detail}</p>
    </>}
    {error && <p role="alert">{error}</p>}
  </section>
}

export function PendingImport({ refresh }: {refresh: () => Promise<void>}) {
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
    } catch { setMessage('无法读取待导入链接') }
  }
  useEffect(() => {
    const off = window.runtime?.EventsOn('deeplink:pending', () => void load())
    void load()
    return () => { revision.current++; off?.() }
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
    } catch { setMessage('未完成导入，请检查链接是否重复、过期或不可用') }
    finally { await load(); setBusy(false) }
  }
  return <>
    {pending && <div className="fixed inset-0 z-[80] grid place-items-center bg-black/40">
      <section role="dialog" aria-modal="true" aria-label="确认导入订阅" className={panel + ' w-96 break-all'}>
        <h2 className="text-base font-semibold">确认导入订阅</h2>
        <p>{pending.scheme} · {pending.maskedUrl}</p>
        <p className="text-xs">仅在信任此来源时确认，确认后才会下载订阅。</p>
        <input autoFocus maxLength={50} className="w-full rounded-lg border p-2" aria-label="分组备注" placeholder="分组备注（可选）" value={name} onChange={e => setName(e.target.value)} />
        <div className="flex justify-end gap-2"><button className={action} data-dismiss disabled={busy} onClick={() => void finish(false)}>取消</button><button className={action} disabled={busy} onClick={() => void finish(true)}>确认导入</button></div>
      </section>
    </div>}
    {message && <button role="status" className={panel} onClick={() => setMessage('')}>{message} ×</button>}
  </>
}

export function useSpeedProgress(refresh: () => Promise<void>, testing: boolean, foreground: boolean) {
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
      if (old?.taskId !== next.taskId) { setMetrics({}); setCancelling(false); setError('') }
      last.current = { ...next, running }
      setTask(last.current)
      if (progress) {
        const { nodeId, latencyMs, speedBps } = progress
        setMetrics(prev => ({ ...prev, [nodeId]: { ...(latencyMs != null && { latencyMs }), ...(speedBps != null && { speedBps }) } }))
      }
      if (!running) {
        setCancelling(false)
        void refresh().then(() => { if (last.current?.taskId === next.taskId) setMetrics({}) })
      }
    }
    const offProgress = window.runtime?.EventsOn<SpeedProgress>('speedtest:progress', e => receive(e, true, e))
    const offDone = window.runtime?.EventsOn<SpeedTask>('speedtest:done', e => receive(e, false))
    const read = () => getWailsApp()?.GetSpeedTestState?.().then(v => v.kind && receive({ ...v, kind: v.kind }, !!v.running), () => setError('无法读取测速进度'))
    if (foreground) void read()
    const timer = !foreground ? undefined : setInterval(() => { if (testing || last.current?.running) void read() }, testing ? 500 : 1500)
    return () => { alive = false; offProgress?.(); offDone?.(); clearInterval(timer) }
  }, [refresh, testing, foreground])
  const cancel = async () => {
    setCancelling(true)
    try { await getWailsApp()?.CancelSpeedTest?.() }
    catch { setError('取消测速失败'); setCancelling(false) }
  }
  return { task, metrics, cancel, cancelling, error }
}
