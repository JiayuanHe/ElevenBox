import { useMemo, useState } from 'react'
import { copyText } from '../lib/safety'
import {
  ArrowDownToLine,
  ArrowUpDown,
  CalendarClock,
  Check,
  Copy,
  Folder,
  Gauge,
  Link2,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Sparkles,
  Star,
  Trash2,
  Upload,
  X,
  Zap,
} from 'lucide-react'
import type { NodeItem, SubscriptionItem } from '../types'
import { formatBytes, formatSpeed } from '../lib/format'

type NodeSortMode = 'default' | 'latency' | 'speed'

interface Props {
  nodes: NodeItem[]
  subscriptions: SubscriptionItem[]
  selectedNodeId: string
  testingMode: 'idle' | 'latency' | 'speed'
  testingNodeId: string | null
  refreshFailures: string[]
  onImport: (name: string, content: string) => Promise<boolean>
  onRefreshSub: (subId: string) => Promise<void>
  onRefreshAllSubs: () => Promise<void>
  onUpdateSub: (subId: string, newName: string, newUrl: string) => Promise<void>
  onDeleteSub: (subId: string) => Promise<boolean>
  onSelect: (id: string) => void
  onTogglePin: (id: string) => Promise<void>
  onDelete: (id: string) => void
  onTestLatencyGroup: (subId: string) => void
  onTestSpeedGroup: (subId: string) => void
  onTestSingle: (id: string) => void
  onSelectFastest: () => void
}

function formatExpireDate(unixSec?: number): { text: string; expired: boolean } | null {
  if (!unixSec || unixSec <= 0) return null
  const ms = unixSec * 1000
  const d = new Date(ms)
  if (Number.isNaN(d.getTime())) return null
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const expired = ms < Date.now()
  return {
    text: expired ? `已于 ${y}-${m}-${day} 过期` : `${y}-${m}-${day} 到期`,
    expired,
  }
}

function latencyBadge(ms: number) {
  if (ms < 0)
    return {
      text: '超时',
      cls: 'bg-rose-50 text-rose-600 border-rose-200 dark:bg-rose-500/15 dark:text-rose-300 dark:border-rose-500/30',
    }
  if (ms === 0)
    return {
      text: '待测延迟',
      cls: 'bg-slate-100 text-slate-500 border-slate-200 dark:bg-slate-800/80 dark:text-slate-400 dark:border-slate-700/80',
    }
  if (ms < 220)
    return {
      text: `${ms} ms`,
      cls: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-500/15 dark:text-emerald-300 dark:border-emerald-500/30',
    }
  if (ms < 450)
    return {
      text: `${ms} ms`,
      cls: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-500/15 dark:text-amber-300 dark:border-amber-500/30',
    }
  return {
    text: `${ms} ms`,
    cls: 'bg-rose-50 text-rose-600 border-rose-200 dark:bg-rose-500/15 dark:text-rose-300 dark:border-rose-500/30',
  }
}

function speedBadge(bps: number) {
  if (bps < 0)
    return {
      text: '测速失败',
      cls: 'bg-rose-50 text-rose-600 border-rose-200 dark:bg-rose-500/10 dark:text-rose-300 dark:border-rose-500/25',
    }
  if (!bps || bps === 0)
    return {
      text: '待测网速',
      cls: 'bg-slate-100 text-slate-500 border-slate-200 dark:bg-slate-800/80 dark:text-slate-500 dark:border-slate-700/70',
    }
  if (bps >= 5 * 1024 * 1024) {
    return {
      text: formatSpeed(bps),
      cls: 'bg-sky-50 text-sky-700 border-sky-200 dark:bg-sky-500/15 dark:text-sky-300 dark:border-sky-500/30',
    }
  }
  if (bps >= 1 * 1024 * 1024) {
    return {
      text: formatSpeed(bps),
      cls: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-500/15 dark:text-emerald-300 dark:border-emerald-500/30',
    }
  }
  return {
    text: formatSpeed(bps),
    cls: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-500/15 dark:text-amber-300 dark:border-amber-500/30',
  }
}

export function NodesView({
  nodes,
  refreshFailures,
  subscriptions,
  selectedNodeId,
  testingMode,
  testingNodeId,
  onImport,
  onRefreshSub,
  onRefreshAllSubs,
  onUpdateSub,
  onDeleteSub,
  onSelect,
  onTogglePin,
  onDelete,
  onTestLatencyGroup,
  onTestSpeedGroup,
  onTestSingle,
  onSelectFastest,
}: Props) {
  const testing = testingMode !== 'idle' || testingNodeId !== null
  const [copyFailed, setCopyFailed] = useState(false)
  const [name, setName] = useState('')
  const [content, setContent] = useState('')
  const [batch, setBatch] = useState(false)
  const [importing, setImporting] = useState(false)
  const [activeGroupId, setActiveGroupId] = useState<string>('all')
  const [refreshingSubId, setRefreshingSubId] = useState<string | null>(null)
  const [refreshingAll, setRefreshingAll] = useState(false)
  const [editingSubId, setEditingSubId] = useState<string | null>(null)
  const [editName, setEditName] = useState('')
  const [editUrl, setEditUrl] = useState('')
  const [savingSub, setSavingSub] = useState(false)
  const [copiedUrl, setCopiedUrl] = useState(false)
  const [nodeSearch, setNodeSearch] = useState('')
  const [sortMode, setSortMode] = useState<NodeSortMode>('default')
  const [pinnedOnly, setPinnedOnly] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!content.trim()) return
    setImporting(true)
    try {
      if (!await onImport(name, content)) return
      setName('')
      setContent('')
      setBatch(false)
    } finally {
      setImporting(false)
    }
  }

  const subNameById = useMemo(() => new Map(subscriptions.map((s) => [s.id, s.name])), [subscriptions])
  const remoteSubCount = useMemo(
    () => subscriptions.filter((s) => Boolean(s.url?.trim())).length,
    [subscriptions],
  )
  const currentSub =
    activeGroupId === 'all' ? null : subscriptions.find((s) => s.id === activeGroupId) ?? null
  const effectiveGroupId = currentSub ? activeGroupId : 'all'

  const groupScopedNodes = useMemo(
    () =>
      effectiveGroupId === 'all'
        ? nodes
        : nodes.filter((n) => n.subscriptionId === effectiveGroupId),
    [nodes, effectiveGroupId],
  )

  const pinnedCount = useMemo(
    () => groupScopedNodes.filter((n) => Boolean(n.pinned)).length,
    [groupScopedNodes],
  )

  const trimmedSearch = nodeSearch.trim().toLowerCase()
  const filteredNodes = useMemo(() => {
    const list = groupScopedNodes.filter((n) => {
      if (pinnedOnly && !n.pinned) return false
      if (!trimmedSearch) return true
      const groupLabel = (n.subscriptionId ? subNameById.get(n.subscriptionId) : '') || n.groupName || ''
      return (
        n.name.toLowerCase().includes(trimmedSearch) ||
        n.protocol.toLowerCase().includes(trimmedSearch) ||
        n.server.toLowerCase().includes(trimmedSearch) ||
        groupLabel.toLowerCase().includes(trimmedSearch)
      )
    })

    return [...list].sort((a, b) => {
      // Pinned favorites always stay at top
      const pinDiff = Number(Boolean(b.pinned)) - Number(Boolean(a.pinned))
      if (pinDiff !== 0) return pinDiff

      if (sortMode === 'latency') {
        const la = a.latencyMs > 0 ? a.latencyMs : Number.MAX_SAFE_INTEGER
        const lb = b.latencyMs > 0 ? b.latencyMs : Number.MAX_SAFE_INTEGER
        return la - lb
      }
      if (sortMode === 'speed') {
        const sa = a.speedBps > 0 ? a.speedBps : -1
        const sb = b.speedBps > 0 ? b.speedBps : -1
        if (sb !== sa) return sb - sa
        const la = a.latencyMs > 0 ? a.latencyMs : Number.MAX_SAFE_INTEGER
        const lb = b.latencyMs > 0 ? b.latencyMs : Number.MAX_SAFE_INTEGER
        return la - lb
      }
      return 0
    })
  }, [groupScopedNodes, pinnedOnly, trimmedSearch, sortMode, subNameById])

  const handleRefresh = async (subId: string) => {
    setRefreshingSubId(subId)
    try {
      await onRefreshSub(subId)
    } finally {
      setRefreshingSubId(null)
    }
  }

  const handleRefreshAll = async () => {
    setRefreshingAll(true)
    try {
      await onRefreshAllSubs()
    } finally {
      setRefreshingAll(false)
    }
  }

  const openEditSub = (sub: SubscriptionItem) => {
    setActiveGroupId(sub.id)
    setEditingSubId(sub.id)
    setEditName(sub.name)
    setEditUrl(sub.url || '')
  }

  const saveEditSub = async (subId: string) => {
    if (!editName.trim() || savingSub) return
    setSavingSub(true)
    try {
      await onUpdateSub(subId, editName.trim(), editUrl.trim())
      setEditingSubId(null)
    } catch {
      // Keep edit form open so user can fix validation error
    } finally {
      setSavingSub(false)
    }
  }

  const copySubscriptionUrl = async (urlText: string) => {
    const text = urlText.trim()
    if (!text) return
    setCopiedUrl(false)
    setCopyFailed(false)
    try {
      await copyText(text)
      setCopiedUrl(true)
      setTimeout(() => setCopiedUrl(false), 1800)
    } catch {
      setCopyFailed(true)
    }
  }

  const handleDeleteGroup = async (subId: string) => {
    if (!await onDeleteSub(subId)) return
    if (activeGroupId === subId) {
      setActiveGroupId('all')
    }
  }

  return (
    <div className="space-y-5">
      {refreshFailures.length > 0 && (
        <div role="alert" className="break-all rounded-lg bg-amber-100 p-3 text-xs text-amber-900">
          批量刷新诊断，可选择分组单独重试：{refreshFailures.join('、')}
        </div>
      )}
      {copyFailed && <p role="alert" className="text-xs text-rose-600">复制失败，请在编辑时选中订阅链接手动复制。</p>}
      <form
        onSubmit={handleSubmit}
        className="flex flex-col gap-2.5 rounded-2xl border border-slate-200/90 bg-white px-4 py-3.5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none"
      >
        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
          <div className="flex flex-wrap items-center gap-x-3">
            <h2 className="text-sm font-bold leading-6 text-slate-900 dark:text-slate-100">导入订阅或节点</h2>
            <span className="text-xs leading-5 text-slate-600 dark:text-slate-400">支持订阅链接、分享链接与 JSON</span>
          </div>
          <button type="button" aria-expanded={batch} aria-controls="import-content"
            onClick={() => setBatch(!batch)}
            className="flex items-center gap-1.5 text-xs font-medium leading-6 text-slate-600 hover:text-emerald-700 dark:text-slate-300">
            多行 / 批量
            <span aria-hidden className={batch ? 'rounded-full bg-emerald-500 p-0.5' : 'rounded-full bg-slate-300 p-0.5 dark:bg-slate-600'}>
              <span className={batch ? 'ml-3 block size-3 rounded-full bg-white dark:bg-slate-950' : 'mr-3 block size-3 rounded-full bg-white'} />
            </span>
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <textarea
            id="import-content"
            aria-label="订阅链接、分享链接或 JSON"
            rows={batch ? 3 : 1}
            wrap={batch ? 'soft' : 'off'}
            spellCheck={false}
            disabled={importing}
            value={content}
            onChange={e => {
              const value = e.target.value
              setContent(value)
              if (value.includes('\n')) setBatch(true)
            }}
            placeholder="粘贴订阅或节点链接"
            className={'eb-import-field min-w-[min(100%,11rem)] flex-1 resize-none ' + (batch ? 'h-20 overflow-auto' : 'h-10 overflow-hidden')}
          />
          <input
            type="text"
            disabled={importing}
            value={name}
            onChange={e => setName(e.target.value)}
            placeholder="分组备注（可选）"
            aria-label="分组备注（可选）"
            className="eb-import-field h-10 w-46 max-w-full"
          />
          <button
            type="submit"
            disabled={importing || !content.trim()}
            className="eb-import-submit inline-flex h-10 shrink-0 items-center justify-center gap-1.5 bg-emerald-500 px-4 text-sm font-semibold enabled:hover:brightness-95"
          >
            {importing ? <Upload className="h-4 w-4 animate-bounce" /> : <Plus className="h-4 w-4" />}
            导入
          </button>
        </div>
      </form>

      {remoteSubCount === 0 && (
        <p className="text-xs text-slate-500">当前没有可刷新的远程订阅链接</p>
      )}

      {/* Group Tabs & Subscription Management Bar */}
      {subscriptions.length > 0 && (
        <div className="space-y-2.5">
          <div className="flex flex-wrap items-center gap-2">
            <button
              onClick={() => setActiveGroupId('all')}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                effectiveGroupId === 'all'
                  ? 'border-emerald-500/50 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900/70 dark:text-slate-400 dark:hover:border-slate-700 dark:hover:text-slate-200'
              }`}
            >
              全部节点
              <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:bg-slate-950/60 dark:text-slate-300">
                {nodes.length}
              </span>
            </button>

            {subscriptions.map((sub) => {
              const count = nodes.filter((n) => n.subscriptionId === sub.id).length
              const active = effectiveGroupId === sub.id
              const isRefreshing = refreshingSubId === sub.id
              return (
                <div
                  key={sub.id}
                  className={`inline-flex cursor-pointer items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
                    active
                      ? 'border-emerald-500/50 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                      : 'border-slate-200 bg-white text-slate-700 hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900/70 dark:text-slate-300 dark:hover:border-slate-700 dark:hover:text-slate-100'
                  }`}
                >
                  <button type="button" className="flex items-center gap-1.5" aria-pressed={active}
                    onClick={() => setActiveGroupId(sub.id)}>
                    <Folder className="h-3.5 w-3.5" />
                  <span>{sub.name}</span>
                  <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:bg-slate-950/60 dark:text-slate-300">
                    {count}
                  </span>
                  </button>
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation()
                      openEditSub(sub)
                    }}
                    title={`编辑「${sub.name}」分组备注与订阅链接`}
                    className="ml-0.5 rounded p-0.5 text-slate-400 transition hover:bg-slate-100 hover:text-emerald-600 dark:hover:bg-slate-800 dark:hover:text-emerald-300"
                  >
                    <Pencil className="h-3 w-3" />
                  </button>
                  {sub.url && (
                    <button
                      type="button"
                      disabled={isRefreshing || refreshingAll}
                      onClick={(e) => {
                        e.stopPropagation()
                        void handleRefresh(sub.id)
                      }}
                      title={`刷新「${sub.name}」分组的订阅节点`}
                      className="ml-0.5 rounded p-0.5 text-slate-400 transition hover:bg-slate-100 hover:text-emerald-600 disabled:opacity-50 dark:hover:bg-slate-800 dark:hover:text-emerald-300"
                    >
                      <RefreshCw
                        className={`h-3 w-3 ${isRefreshing ? 'animate-spin text-emerald-500' : ''}`}
                      />
                    </button>
                  )}
                </div>
              )
            })}

            {remoteSubCount >= 2 && (
              <button
                type="button"
              disabled={refreshingAll || !!refreshingSubId}
                onClick={() => void handleRefreshAll()}
                title="一键刷新所有远程订阅分组"
                className="ml-auto inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:border-emerald-500/50 hover:text-emerald-700 disabled:opacity-50 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300 dark:hover:text-emerald-300"
              >
                <RefreshCw className={`h-3 w-3 ${refreshingAll ? 'animate-spin text-emerald-500' : ''}`} />
                {refreshingAll ? '刷新中...' : '刷新全部订阅'}
              </button>
            )}
          </div>

          {currentSub && (() => {
            const totalTraffic = currentSub.totalTraffic ?? 0
            const usedTraffic = (currentSub.usedUpload ?? 0) + (currentSub.usedDownload ?? 0)
            const remainTraffic = Math.max(0, totalTraffic - usedTraffic)
            const usedPct =
              totalTraffic > 0 ? Math.min(100, Math.round((usedTraffic / totalTraffic) * 100)) : 0
            const expireInfo = formatExpireDate(currentSub.expireAt)
            const hasQuotaMeta = totalTraffic > 0 || Boolean(expireInfo)

            return (
              <div className="space-y-2.5 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs shadow-2xs dark:border-slate-800/90 dark:bg-slate-900/50 dark:shadow-none">
                {editingSubId === currentSub.id ? (
                  <div className="space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-semibold text-slate-900 dark:text-slate-100">
                        编辑分组与订阅链接
                      </span>
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          disabled={savingSub || !editName.trim()}
                          onClick={() => void saveEditSub(currentSub.id)}
                          className="inline-flex items-center gap-1 rounded-lg bg-emerald-500 px-3 py-1 font-medium text-white transition hover:bg-emerald-600 disabled:opacity-50 dark:text-slate-950"
                        >
                          <Check className="h-3.5 w-3.5" />
                          {savingSub ? '保存中...' : '保存'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setEditingSubId(null)}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-slate-600 transition hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300 dark:hover:bg-slate-700"
                        >
                          <X className="h-3.5 w-3.5" />
                          取消
                        </button>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 gap-2.5 md:grid-cols-12">
                      <div className="md:col-span-3">
                        <label className="mb-1 block text-[11px] text-slate-500 dark:text-slate-400">
                          分组备注
                        </label>
                        <input
                          type="text"
                          value={editName}
                          onChange={(e) => setEditName(e.target.value)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') void saveEditSub(currentSub.id)
                            if (e.key === 'Escape') setEditingSubId(null)
                          }}
                          autoFocus
                          placeholder="分组名称"
                          className="w-full rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950"
                        />
                      </div>

                      <div className="md:col-span-9">
                        <label className="mb-1 block text-[11px] text-slate-500 dark:text-slate-400">
                          订阅链接（支持查看、复制或更换）
                        </label>
                        <div className="flex items-center gap-1.5">
                          <input
                            type="password"
                            autoComplete="off"
                            spellCheck={false}
                            value={editUrl}
                            onChange={(e) => setEditUrl(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') void saveEditSub(currentSub.id)
                              if (e.key === 'Escape') setEditingSubId(null)
                            }}
                            placeholder="https://... 远程订阅地址（留空则为本地手动导入分组）"
                            className="min-w-0 flex-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950"
                          />
                          <button
                            type="button"
                            disabled={!editUrl.trim()}
                            onClick={() => void copySubscriptionUrl(editUrl)}
                            title="复制当前订阅链接"
                            className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-medium text-slate-700 transition hover:border-emerald-500/50 hover:text-emerald-700 disabled:opacity-40 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:text-emerald-300"
                          >
                            {copiedUrl ? (
                              <>
                                <Check className="h-3.5 w-3.5 text-emerald-500" />
                                <span className="text-emerald-600 dark:text-emerald-400">已复制</span>
                              </>
                            ) : (
                              <>
                                <Copy className="h-3.5 w-3.5" />
                                复制链接
                              </>
                            )}
                          </button>
                        </div>
                      </div>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span className="font-semibold text-slate-900 dark:text-slate-100">
                          分组：{currentSub.name}
                        </span>
                        <button
                          type="button"
                          onClick={() => openEditSub(currentSub)}
                          title="编辑分组备注与订阅链接"
                          className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-slate-500 transition hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
                        >
                          <Pencil className="h-3 w-3" />
                          编辑
                        </button>
                        {!currentSub.url && (
                          <span className="text-[11px] text-slate-400">
                            · 本地手动导入
                          </span>
                        )}
                      </div>

                      <div className="flex items-center gap-2">
                        {currentSub.url && (
                          <button
                            disabled={refreshingAll || refreshingSubId === currentSub.id}
                            onClick={() => void handleRefresh(currentSub.id)}
                            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 font-medium text-slate-700 transition hover:border-emerald-500/50 hover:text-emerald-700 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-800/80 dark:text-slate-200 dark:hover:text-emerald-300"
                          >
                            <RefreshCw
                              className={`h-3 w-3 ${refreshingSubId === currentSub.id ? 'animate-spin' : ''}`}
                            />
                            刷新订阅
                          </button>
                        )}
                        <button
                          onClick={() => void handleDeleteGroup(currentSub.id)}
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 font-medium text-rose-600 transition hover:bg-rose-100 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-300 dark:hover:bg-rose-500/20"
                        >
                          <Trash2 className="h-3 w-3" />
                          删除整组
                        </button>
                      </div>
                    </div>

                    {currentSub.url && (
                      <div className="flex items-center gap-2 rounded-lg border border-slate-200/80 bg-slate-50/80 px-2.5 py-1.5 dark:border-slate-800 dark:bg-slate-950/60">
                        <Link2 className="h-3.5 w-3.5 shrink-0 text-slate-400" />
                        <span
                          className="min-w-0 flex-1 select-all truncate font-mono text-[11px] text-slate-600 dark:text-slate-300"
                        >
                          订阅链接已隐藏
                        </span>
                        <button
                          type="button"
                          onClick={() => void copySubscriptionUrl(currentSub.url)}
                          title="复制订阅链接"
                          className="inline-flex shrink-0 items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-600 transition hover:border-emerald-500/50 hover:text-emerald-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:hover:text-emerald-300"
                        >
                          {copiedUrl ? (
                            <>
                              <Check className="h-3 w-3 text-emerald-500" />
                              <span className="text-emerald-600 dark:text-emerald-400">已复制</span>
                            </>
                          ) : (
                            <>
                              <Copy className="h-3 w-3" />
                              复制链接
                            </>
                          )}
                        </button>
                      </div>
                    )}
                  </div>
                )}

                {/* Subscription Quota & Expiration Info (parsed from Subscription-Userinfo header) */}
                {hasQuotaMeta && (
                  <div className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 pt-2 dark:border-slate-800/80">
                    {totalTraffic > 0 && (
                      <div className="flex min-w-[220px] flex-1 items-center gap-3">
                        <span className="shrink-0 text-slate-500 dark:text-slate-400">
                          套餐余量：
                          <strong className="font-mono text-slate-800 dark:text-slate-100">
                            {formatBytes(remainTraffic)}
                          </strong>
                          <span className="ml-1 font-mono text-[11px] text-slate-400">
                            / {formatBytes(totalTraffic)}
                          </span>
                        </span>
                        <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-200 dark:bg-slate-800">
                          <div
                            style={{ width: `${usedPct}%` }}
                            className={`h-full rounded-full transition-all ${
                              usedPct >= 90
                                ? 'bg-rose-500'
                                : usedPct >= 75
                                  ? 'bg-amber-500'
                                  : 'bg-emerald-500'
                            }`}
                          />
                        </div>
                        <span className="shrink-0 font-mono text-[11px] text-slate-400">
                          已用 {usedPct}%
                        </span>
                      </div>
                    )}

                    {expireInfo && (
                      <span
                        className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-mono text-[11px] font-medium ${
                          expireInfo.expired
                            ? 'bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-300'
                            : 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300'
                        }`}
                      >
                        <CalendarClock className="h-3 w-3" />
                        {expireInfo.text}
                      </span>
                    )}
                  </div>
                )}
              </div>
            )
          })()}
        </div>
      )}

      {/* Node List Header + Search & Sort Controls */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="text-sm font-medium text-slate-700 dark:text-slate-300">
            {currentSub ? `分组「${currentSub.name}」节点` : '可用节点'}{' '}
            <span className="ml-1 rounded-md bg-slate-200/80 px-2 py-0.5 text-xs text-slate-700 dark:bg-slate-800 dark:text-slate-300">
              {trimmedSearch || pinnedOnly
                ? `${filteredNodes.length} / ${groupScopedNodes.length}`
                : filteredNodes.length}
            </span>
              {testingMode !== 'idle' && (
              <span className="ml-2 text-xs text-sky-600 dark:text-sky-300">
                {testingMode === 'latency'
                  ? '正在并发探测真实代理延迟（约 1~2 秒）...'
                  : '正在稳态采样真实下载带宽（自动跳过慢启动）...'}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              disabled={testing || groupScopedNodes.length === 0}
              onClick={() => onTestLatencyGroup(effectiveGroupId)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-medium text-slate-700 shadow-2xs transition hover:border-slate-300 disabled:opacity-50 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-200 dark:shadow-none dark:hover:border-slate-700"
            >
              <Zap
                className={`h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400 ${
                  testingMode === 'latency' ? 'animate-pulse' : ''
                }`}
              />
              {testingMode === 'latency'
                ? '测延迟中...'
                : currentSub
                  ? '测本组延迟'
                  : '极速测延迟'}
            </button>
            <button
              disabled={testing || groupScopedNodes.length === 0}
              onClick={() => onTestSpeedGroup(effectiveGroupId)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-sky-200 bg-sky-50 px-3.5 py-2 text-xs font-medium text-sky-700 transition hover:bg-sky-100 disabled:opacity-50 dark:border-sky-500/35 dark:bg-sky-500/10 dark:text-sky-200 dark:hover:bg-sky-500/20"
            >
              <Gauge className={`h-3.5 w-3.5 ${testingMode === 'speed' ? 'animate-spin' : ''}`} />
              {testingMode === 'speed' ? '测网速中...' : currentSub ? '测本组网速' : '真测网速'}
            </button>
            <button
              disabled={testing || nodes.length === 0}
              onClick={onSelectFastest}
              className="inline-flex items-center gap-1.5 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2 text-xs font-medium text-emerald-700 transition hover:bg-emerald-100 disabled:opacity-50 dark:border-emerald-500/40 dark:bg-emerald-500/10 dark:text-emerald-300 dark:hover:bg-emerald-500/20"
            >
              <Sparkles className="h-3.5 w-3.5" />
              {nodes.length > 6 ? '全局优选（测延迟）' : '全局优选（测网速）'}
            </button>
          </div>
        </div>

        {/* Search + Sort + Favorites Bar */}
        {groupScopedNodes.length > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <div className="relative flex w-full items-center sm:w-72">
              <Search className="pointer-events-none absolute left-3 h-3.5 w-3.5 text-slate-400" />
              <input
                type="text"
                value={nodeSearch}
                onChange={(e) => setNodeSearch(e.target.value)}
                placeholder="搜索节点名 / 协议 / 地区 / 地址"
                className="w-full rounded-xl border border-slate-200 bg-white py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:outline-none dark:border-slate-800 dark:bg-slate-900 dark:text-slate-100 dark:placeholder:text-slate-500"
              />
              {nodeSearch && (
                <button
                  type="button"
                  onClick={() => setNodeSearch('')}
                  title="清除搜索"
                  className="absolute right-2 rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-1.5 text-xs">
              <span className="inline-flex items-center gap-1 text-slate-400">
                <ArrowUpDown className="h-3 w-3" />
                排序
              </span>
              {(
                [
                  { id: 'default', label: '默认' },
                  { id: 'latency', label: '延迟最低' },
                  { id: 'speed', label: '网速最快' },
                ] as const
              ).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setSortMode(opt.id)}
                  className={`rounded-lg border px-2.5 py-1 font-medium transition ${
                    sortMode === opt.id
                      ? 'border-emerald-500/50 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                      : 'border-slate-200 bg-white text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
                  }`}
                >
                  {opt.label}
                </button>
              ))}

              <button
                type="button"
                onClick={() => setPinnedOnly((v) => !v)}
                className={`ml-1 inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 font-medium transition ${
                  pinnedOnly
                    ? 'border-amber-400/60 bg-amber-50 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
                    : 'border-slate-200 bg-white text-slate-600 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
                }`}
              >
                <Star className={`h-3 w-3 ${pinnedOnly ? 'fill-amber-400 text-amber-500' : ''}`} />
                仅收藏{pinnedCount > 0 ? ` (${pinnedCount})` : ''}
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Node Cards Grid */}
      {filteredNodes.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white/60 p-12 text-center text-sm text-slate-500 dark:border-slate-800 dark:bg-transparent dark:text-slate-400">
          {nodes.length === 0
            ? '还没有任何节点，在上方粘贴订阅链接或分享链接即可一键导入。'
            : trimmedSearch
              ? `未找到匹配「${nodeSearch.trim()}」的节点。`
              : pinnedOnly
                ? '当前还没有收藏置顶的节点，点击任意节点卡片右上角星标即可收藏。'
                : '当前分组下暂无节点。'}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {filteredNodes.map((node) => {
            const active = node.id === selectedNodeId
            const isRowTesting = testingNodeId === node.id
            const lat = latencyBadge(node.latencyMs)
            const spd = speedBadge(node.speedBps)
            const groupLabel =
              (node.subscriptionId ? subNameById.get(node.subscriptionId) : '') || node.groupName

            return (
              <div
                key={node.id}
                onClick={() => onSelect(node.id)}
                className={`group flex cursor-pointer flex-col justify-between gap-3 rounded-2xl border p-4 transition-all ${
                  active
                    ? 'border-emerald-500/60 bg-emerald-50/70 shadow-xs dark:bg-emerald-500/10'
                    : 'border-slate-200/90 bg-white shadow-2xs hover:border-slate-300 dark:border-slate-800/90 dark:bg-slate-900/60 dark:shadow-none dark:hover:border-slate-700'
                }`}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      {active && (
                        <span className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white dark:text-slate-950">
                          <Check className="h-3 w-3 stroke-[3]" />
                        </span>
                      )}
                      <button type="button" aria-pressed={active}
                        className="truncate text-left text-sm font-semibold text-slate-900 dark:text-slate-100">
                        {node.name}
                      </button>
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500 dark:text-slate-400">
                      <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] uppercase text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                        {node.protocol}
                      </span>
                      {groupLabel && effectiveGroupId === 'all' && (
                        <span className="inline-flex items-center gap-1 rounded bg-emerald-50 px-1.5 py-0.5 text-[11px] text-emerald-700 dark:bg-slate-800/90 dark:text-emerald-300/90">
                          <Folder className="h-2.5 w-2.5" />
                          {groupLabel}
                        </span>
                      )}
                      <span className="truncate font-mono">
                        {node.server}:{node.port}
                      </span>
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-1">
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        void onTogglePin(node.id)
                      }}
                      title={node.pinned ? '取消收藏置顶' : '收藏并置顶该节点'}
                      className={`rounded-lg p-1.5 transition ${
                        node.pinned
                          ? 'text-amber-500 hover:bg-amber-50 dark:text-amber-400 dark:hover:bg-amber-500/15'
                          : 'text-slate-400 hover:bg-amber-50 hover:text-amber-500 dark:hover:bg-amber-500/15 dark:hover:text-amber-300'
                      }`}
                    >
                      <Star className={`h-4 w-4 ${node.pinned ? 'fill-amber-400' : ''}`} />
                    </button>
                    <button
                      disabled={testing || isRowTesting}
                      onClick={(e) => {
                        e.stopPropagation()
                        onTestSingle(node.id)
                      }}
                      title="单独测试该节点的延迟与真实下载网速"
                      className="rounded-lg p-1.5 text-slate-400 transition hover:bg-sky-50 hover:text-sky-600 disabled:opacity-50 dark:hover:bg-sky-500/15 dark:hover:text-sky-300"
                    >
                      <Gauge
                        className={`h-4 w-4 ${isRowTesting ? 'animate-spin text-sky-500' : ''}`}
                      />
                    </button>
                    <button
                      onClick={(e) => {
                        e.stopPropagation()
                        onDelete(node.id)
                      }}
                      title="删除节点"
                      className="rounded-lg p-1.5 text-slate-400 opacity-0 focus:opacity-100 transition hover:bg-rose-50 hover:text-rose-600 group-hover:opacity-100 dark:text-slate-500 dark:hover:bg-rose-500/15 dark:hover:text-rose-300"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>

                {/* Dual Metrics: Latency + Real Download Speed */}
                <div className="flex items-center justify-between gap-2 border-t border-slate-100 pt-2.5 dark:border-slate-800/70">
                  <div className="flex items-center gap-2">
                    <span key={lat.text} className={`eb-enter rounded-lg border px-2 py-0.5 font-mono text-xs ${lat.cls}`}>
                      {isRowTesting ? '测延迟...' : lat.text}
                    </span>
                    <span
                      key={spd.text} className={`eb-enter inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 font-mono text-xs ${spd.cls}`}
                    >
                      <ArrowDownToLine className="h-3 w-3" />
                      {isRowTesting ? '测网速...' : spd.text}
                    </span>
                  </div>
                  {active && (
                    <span className="text-[11px] font-medium text-emerald-600 dark:text-emerald-400">
                      当前节点
                    </span>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
