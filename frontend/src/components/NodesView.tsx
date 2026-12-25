import { useEffect, useMemo, useState } from 'react'
import { copyText } from '../lib/safety'
import {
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
import type {
  NodeBaseValues,
  NodeItem,
  NodeOverride,
  NodeOverridePatch,
  NodeOverrideResult,
  SubscriptionItem,
} from '../types'
import { formatBytes, formatSpeed, nodeRegionCode } from '../lib/format'
import { NodeEditDialog } from './NodeEditDialog'

type NodeSortMode = 'default' | 'latency' | 'speed'

interface Props {
  nodes: NodeItem[]
  subscriptions: SubscriptionItem[]
  nodeOverrides?: Record<string, Record<string, NodeOverride>>
  baseValues?: Record<string, NodeBaseValues>
  selectedNodeId: string
  connected?: boolean
  activeNodeId?: string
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
  onUpdateNodeOverride: (id: string, patch: NodeOverridePatch) => Promise<NodeOverrideResult>
  onResetNodeOverride: (id: string) => Promise<NodeOverrideResult>
  onTestLatencyGroup: (subId: string) => void
  onTestSpeedGroup: (subId: string) => void
  onTestSingle: (id: string) => void
  onSelectFastest: (groupId: string) => void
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

function latencyDotColor(ms: number): string {
  if (ms < 0) return 'var(--eb-danger)'
  if (ms === 0) return 'var(--eb-ink-muted)'
  if (ms < 150) return 'var(--eb-live)'
  if (ms < 350) return 'var(--eb-warn)'
  return 'var(--eb-danger)'
}

function latencyText(ms: number): string {
  if (ms < 0) return '超时'
  if (ms === 0) return '待测延迟'
  return `${ms} ms`
}

function speedText(bps: number): string {
  if (bps < 0) return '测速失败'
  if (!bps || bps === 0) return '待测网速'
  return formatSpeed(bps)
}

const iconHit =
  'inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md transition'

export function NodesView({
  nodes,
  refreshFailures,
  subscriptions,
  nodeOverrides,
  baseValues,
  selectedNodeId,
  connected = false,
  activeNodeId = '',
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
  onUpdateNodeOverride,
  onResetNodeOverride,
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
  const [importOpen, setImportOpen] = useState(nodes.length === 0)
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
  const [editingNodeId, setEditingNodeId] = useState<string | null>(null)

  useEffect(() => {
    if (nodes.length === 0) setImportOpen(true)
  }, [nodes.length])

  const editingNode = editingNodeId ? nodes.find((node) => node.id === editingNodeId) : undefined
  const editingNodeOverride = editingNode
    ? nodeOverrides?.[editingNode.subscriptionId ?? '']?.[editingNode.id]
    : undefined

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!content.trim()) return
    setImporting(true)
    try {
      if (!(await onImport(name, content))) return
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
    setEditingNodeId(null)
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
    if (!(await onDeleteSub(subId))) return
    if (activeGroupId === subId) setActiveGroupId('all')
  }

  return (
    <div className="min-w-0 space-y-4 overflow-x-hidden">
      {refreshFailures.length > 0 && (
        <div
          role="alert"
          className="break-all rounded-xl border px-3.5 py-2.5 text-xs"
          style={{
            background: 'var(--eb-warn-soft)',
            borderColor: 'color-mix(in srgb, var(--eb-warn) 28%, transparent)',
            color: 'var(--eb-warn-ink)',
          }}
        >
          批量刷新诊断，可选择分组单独重试：{refreshFailures.join('、')}
        </div>
      )}
      {copyFailed && (
        <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
          复制失败，请在编辑时选中订阅链接手动复制。
        </p>
      )}

      <div className="flex min-w-0 flex-wrap items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2 text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
          <span>
            全部可用节点 ·{' '}
            <strong className="font-mono" style={{ color: 'var(--eb-ink)' }}>
              {trimmedSearch || pinnedOnly
                ? `${filteredNodes.length} / ${groupScopedNodes.length}`
                : groupScopedNodes.length}
            </strong>
          </span>
          {testingMode !== 'idle' && (
            <span className="font-medium" style={{ color: 'var(--eb-down)' }}>
              {testingMode === 'latency'
                ? '正在并发探测延迟…'
                : '正在稳态采样下载带宽…'}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {remoteSubCount >= 2 && (
            <button
              type="button"
              disabled={refreshingAll || !!refreshingSubId}
              onClick={() => void handleRefreshAll()}
              title="一键刷新所有远程订阅分组"
              className="eb-btn-ghost"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${refreshingAll ? 'animate-spin' : ''}`} />
              {refreshingAll ? '刷新中...' : '刷新全部'}
            </button>
          )}
          <button
            type="button"
            aria-expanded={importOpen}
            aria-controls="import-drawer"
            onClick={() => setImportOpen((open) => !open)}
            className="eb-btn-solid"
          >
            {importOpen ? '收起导入' : '+ 导入订阅'}
          </button>
        </div>
      </div>

      <div
        id="import-drawer"
        aria-hidden={!importOpen}
        inert={!importOpen}
        className={`grid transition-[grid-template-rows,opacity] duration-300 ease-out ${
          importOpen ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0'
        }`}
      >
        <div className="min-h-0 overflow-hidden">
          <form
            onSubmit={handleSubmit}
            className="eb-card flex flex-col gap-2"
            style={{ padding: '11px 13px' }}
          >
            <div className="flex flex-wrap items-center gap-2">
              <textarea
                id="import-content"
                aria-label="订阅链接、分享链接或 JSON"
                rows={batch ? 3 : 1}
                wrap={batch ? 'soft' : 'off'}
                spellCheck={false}
                disabled={importing}
                value={content}
                onChange={(e) => {
                  const value = e.target.value
                  setContent(value)
                  if (value.includes('\n')) setBatch(true)
                }}
                placeholder="粘贴订阅链接或分享链接（支持 https://、vless://、vmess://、trojan://、ss://）"
                className={
                  'eb-import-field min-w-[min(100%,14rem)] flex-1 resize-none ' +
                  (batch ? 'h-20 overflow-auto' : 'h-[38px] overflow-hidden')
                }
              />
              <input
                type="text"
                disabled={importing}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="分组备注（可选）"
                aria-label="分组备注（可选）"
                className="eb-import-field h-[38px] w-40 max-w-full"
              />
              <button
                type="submit"
                disabled={importing || !content.trim()}
                className="eb-btn-ghost eb-import-submit h-[38px] shrink-0"
              >
                {importing ? <Upload className="h-3.5 w-3.5 animate-bounce" /> : <Plus className="h-3.5 w-3.5" />}
                导入
              </button>
            </div>

            <div className="flex items-center justify-between gap-2 text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
              <span>支持订阅链接、分享链接、Clash YAML 与 sing-box JSON</span>
              <button
                type="button"
                aria-expanded={batch}
                aria-controls="import-content"
                onClick={() => setBatch(!batch)}
                className="eb-link-clean inline-flex items-center gap-1.5 text-[11.5px]"
              >
                多行 / 批量
                <span
                  aria-hidden
                  className="inline-flex h-4 w-7 items-center rounded-full p-0.5 transition"
                  style={{ background: batch ? 'var(--eb-switch-on)' : 'var(--eb-border-strong)' }}
                >
                  <span
                    className="block size-3 rounded-full transition-transform"
                    style={{
                      background: batch ? 'var(--eb-switch-knob)' : '#FFFFFF',
                      transform: batch ? 'translateX(12px)' : 'translateX(0)',
                    }}
                  />
                </span>
              </button>
            </div>
          </form>
        </div>
      </div>

      {remoteSubCount === 0 && (
        <p className="text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
          当前没有可刷新的远程订阅链接
        </p>
      )}

      {subscriptions.length > 0 && (
        <div className="min-w-0 space-y-2.5">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => {
                setActiveGroupId('all')
                setEditingSubId(null)
              }}
              className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition ${
                effectiveGroupId === 'all' ? 'eb-selected' : ''
              }`}
              style={
                effectiveGroupId === 'all'
                  ? undefined
                  : {
                      background: 'var(--eb-surface-2)',
                      borderColor: 'var(--eb-border)',
                      color: 'var(--eb-ink-sub)',
                    }
              }
            >
              全部节点 · {nodes.length}
            </button>

            {subscriptions.map((sub) => {
              const count = nodes.filter((n) => n.subscriptionId === sub.id).length
              const active = effectiveGroupId === sub.id
              return (
                <button
                  key={sub.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => {
                    setActiveGroupId(sub.id)
                    if (editingSubId && editingSubId !== sub.id) setEditingSubId(null)
                  }}
                  className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium transition ${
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
                  {sub.name} · {count}
                </button>
              )
            })}
          </div>

          {currentSub &&
            (() => {
              const totalTraffic = currentSub.totalTraffic ?? 0
              const usedTraffic = (currentSub.usedUpload ?? 0) + (currentSub.usedDownload ?? 0)
              const remainTraffic = Math.max(0, totalTraffic - usedTraffic)
              const usedPct =
                totalTraffic > 0 ? Math.min(100, Math.round((usedTraffic / totalTraffic) * 100)) : 0
              const expireInfo = formatExpireDate(currentSub.expireAt)
              const hasQuotaMeta = totalTraffic > 0 || Boolean(expireInfo)
              const editing = editingSubId === currentSub.id

              return (
                <div className="eb-card space-y-2.5 text-xs" style={{ padding: '12px 15px' }}>
                  {editing ? (
                    <div className="space-y-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-semibold" style={{ color: 'var(--eb-ink)' }}>
                          编辑分组与订阅链接
                        </span>
                        <div className="flex flex-wrap items-center gap-1.5">
                          <button
                            type="button"
                            disabled={savingSub || !editName.trim()}
                            onClick={() => void saveEditSub(currentSub.id)}
                            className="eb-btn-solid"
                            style={{ padding: '5px 11px', fontSize: '11.5px' }}
                          >
                            <Check className="h-3.5 w-3.5" />
                            {savingSub ? '保存中...' : '保存'}
                          </button>
                          <button
                            type="button"
                            onClick={() => setEditingSubId(null)}
                            className="eb-btn-ghost"
                            style={{ padding: '5px 10px', fontSize: '11.5px' }}
                          >
                            <X className="h-3.5 w-3.5" />
                            取消
                          </button>
                        </div>
                      </div>

                      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-12">
                        <div className="md:col-span-3">
                          <label className="mb-1 block text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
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
                            className="eb-inp w-full"
                          />
                        </div>

                        <div className="md:col-span-9">
                          <label className="mb-1 block text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                            订阅链接（支持查看、复制或更换）
                          </label>
                          <div className="flex min-w-0 items-center gap-1.5">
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
                              className="eb-inp min-w-0 flex-1 font-mono"
                            />
                            <button
                              type="button"
                              disabled={!editUrl.trim()}
                              onClick={() => void copySubscriptionUrl(editUrl)}
                              title="复制当前订阅链接"
                              className="eb-btn-ghost shrink-0"
                            >
                              {copiedUrl ? (
                                <>
                                  <Check className="h-3.5 w-3.5" style={{ color: 'var(--eb-live)' }} />
                                  已复制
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
                      <div className="flex min-w-0 flex-wrap items-center justify-between gap-2.5">
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <span className="font-semibold" style={{ color: 'var(--eb-ink)' }}>
                            分组：{currentSub.name}
                          </span>
                          {!currentSub.url && (
                            <span className="text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                              · 本地手动导入
                            </span>
                          )}
                        </div>

                        <div className="flex flex-wrap items-center gap-1.5">
                          {currentSub.url && (
                            <button
                              type="button"
                              disabled={refreshingAll || refreshingSubId === currentSub.id}
                              onClick={() => void handleRefresh(currentSub.id)}
                              title={`更新「${currentSub.name}」分组的订阅节点`}
                              className="eb-btn-ghost"
                              style={{ padding: '4px 10px', fontSize: '11.5px' }}
                            >
                              <RefreshCw
                                className={`h-3 w-3 ${refreshingSubId === currentSub.id ? 'animate-spin' : ''}`}
                              />
                              更新订阅
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => openEditSub(currentSub)}
                            title="编辑分组备注与订阅链接"
                            className="eb-btn-ghost"
                            style={{ padding: '4px 10px', fontSize: '11.5px' }}
                          >
                            <Pencil className="h-3 w-3" />
                            编辑
                          </button>
                          {currentSub.url && (
                            <button
                              type="button"
                              onClick={() => void copySubscriptionUrl(currentSub.url)}
                              title="复制订阅链接"
                              className="eb-btn-ghost"
                              style={{ padding: '4px 10px', fontSize: '11.5px' }}
                            >
                              {copiedUrl ? (
                                <>
                                  <Check className="h-3 w-3" style={{ color: 'var(--eb-live)' }} />
                                  已复制
                                </>
                              ) : (
                                <>
                                  <Copy className="h-3 w-3" />
                                  复制链接
                                </>
                              )}
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => void handleDeleteGroup(currentSub.id)}
                            className="eb-btn-danger"
                            style={{ padding: '4px 10px', fontSize: '11.5px' }}
                          >
                            <Trash2 className="h-3 w-3" />
                            删除整组
                          </button>
                        </div>
                      </div>

                      {currentSub.url && (
                        <div
                          className="flex min-w-0 items-center gap-2 rounded-lg border px-2.5 py-1.5"
                          style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }}
                        >
                          <Link2 className="h-3.5 w-3.5 shrink-0" style={{ color: 'var(--eb-ink-muted)' }} />
                          <span
                            className="min-w-0 flex-1 truncate font-mono text-[11px]"
                            style={{ color: 'var(--eb-ink-sub)' }}
                          >
                            订阅链接已隐藏
                          </span>
                        </div>
                      )}
                    </div>
                  )}

                  {hasQuotaMeta && (
                    <div
                      className="flex flex-wrap items-center justify-between gap-3 border-t pt-2"
                      style={{ borderColor: 'var(--eb-border)' }}
                    >
                      {totalTraffic > 0 && (
                        <div className="flex min-w-[min(100%,200px)] flex-1 items-center gap-3">
                          <span className="shrink-0" style={{ color: 'var(--eb-ink-sub)' }}>
                            套餐余量：
                            <strong className="font-mono" style={{ color: 'var(--eb-ink)' }}>
                              {formatBytes(remainTraffic)}
                            </strong>
                            <span className="ml-1 font-mono text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                              / {formatBytes(totalTraffic)}
                            </span>
                          </span>
                          <div
                            className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full"
                            style={{ background: 'var(--eb-surface-3)' }}
                          >
                            <div
                              style={{
                                width: `${usedPct}%`,
                                background:
                                  usedPct >= 90
                                    ? 'var(--eb-danger)'
                                    : usedPct >= 75
                                      ? 'var(--eb-warn)'
                                      : 'var(--eb-down)',
                              }}
                              className="h-full rounded-full"
                            />
                          </div>
                          <span className="shrink-0 font-mono text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                            已用 {usedPct}%
                          </span>
                        </div>
                      )}

                      {expireInfo && (
                        <span
                          className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-mono text-[11px] font-medium"
                          style={{
                            background: expireInfo.expired ? 'var(--eb-danger-soft)' : 'var(--eb-surface-3)',
                            color: expireInfo.expired ? 'var(--eb-danger-ink, var(--eb-danger))' : 'var(--eb-ink-sub)',
                          }}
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

      {groupScopedNodes.length > 0 && (
        <div className="flex min-w-0 flex-col gap-2">
          <div className="flex min-w-0 flex-col gap-2 min-[980px]:flex-row min-[980px]:items-center min-[980px]:justify-between">
            <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2 min-[980px]:flex-nowrap">
              <div className="relative flex min-w-[150px] max-w-[190px] flex-1 items-center">
                <Search
                  className="pointer-events-none absolute left-3 h-3.5 w-3.5"
                  style={{ color: 'var(--eb-ink-muted)' }}
                />
                <input
                  type="text"
                  value={nodeSearch}
                  onChange={(e) => setNodeSearch(e.target.value)}
                  placeholder="搜索节点名 / 协议 / 地区 / 地址"
                  className="eb-inp w-full min-w-0"
                  style={{ height: '32px', paddingLeft: '30px', paddingRight: '28px', fontSize: '12px' }}
                />
                {nodeSearch && (
                  <button
                    type="button"
                    onClick={() => setNodeSearch('')}
                    title="清除搜索"
                    className="absolute right-2 rounded p-0.5"
                    style={{ color: 'var(--eb-ink-muted)' }}
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="inline-flex items-center gap-1" style={{ color: 'var(--eb-ink-muted)' }}>
                  <ArrowUpDown className="h-3 w-3" />
                  排序
                </span>
                <div className="eb-seg" role="group" aria-label="排序方式">
                  {(
                    [
                      { id: 'default', label: '默认' },
                      { id: 'latency', label: '延迟' },
                      { id: 'speed', label: '网速' },
                    ] as const
                  ).map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      aria-pressed={sortMode === opt.id}
                      onClick={() => setSortMode(opt.id)}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>

                <button
                  type="button"
                  aria-pressed={pinnedOnly}
                  onClick={() => setPinnedOnly((v) => !v)}
                  className={`eb-choice ${pinnedOnly ? 'eb-selected' : ''}`}
                  style={{ padding: '5px 10px' }}
                >
                  <Star className={`h-3 w-3 ${pinnedOnly ? 'fill-current' : ''}`} />
                  仅收藏{pinnedCount > 0 ? ` (${pinnedCount})` : ''}
                </button>
              </div>
            </div>

            <div className="flex shrink-0 flex-nowrap items-center gap-2">
              <button
                type="button"
                disabled={testing || groupScopedNodes.length === 0}
                onClick={() => onTestLatencyGroup(effectiveGroupId)}
                className="eb-btn-ghost"
                style={{ padding: '5px 8px' }}
              >
                <Zap className={`h-3.5 w-3.5 ${testingMode === 'latency' ? 'animate-pulse' : ''}`} />
                {testingMode === 'latency' ? '测延迟中...' : '测延迟'}
              </button>
              <button
                type="button"
                disabled={testing || groupScopedNodes.length === 0}
                onClick={() => onTestSpeedGroup(effectiveGroupId)}
                className="eb-btn-ghost"
                style={{ padding: '5px 8px' }}
              >
                <Gauge className={`h-3.5 w-3.5 ${testingMode === 'speed' ? 'animate-spin' : ''}`} />
                {testingMode === 'speed' ? '测网速中...' : '测网速'}
              </button>
              <button
                type="button"
                disabled={testing || groupScopedNodes.length === 0}
                onClick={() => onSelectFastest(effectiveGroupId)}
                className="eb-btn-ghost"
                style={{ padding: '5px 8px' }}
              >
                <Sparkles className="h-3.5 w-3.5" />
                选最快
              </button>
            </div>
          </div>
        </div>
      )}

      {filteredNodes.length === 0 ? (
        <div
          className="rounded-2xl border border-dashed p-12 text-center text-sm"
          style={{
            borderColor: 'var(--eb-border-strong)',
            background: 'var(--eb-surface-2)',
            color: 'var(--eb-ink-sub)',
          }}
        >
          {nodes.length === 0
            ? '还没有任何节点，点击「+ 导入订阅」粘贴订阅链接或分享链接即可导入。'
            : trimmedSearch
              ? `未找到匹配「${nodeSearch.trim()}」的节点。`
              : pinnedOnly
                ? '当前还没有收藏置顶的节点，点击任意节点卡片的星标即可收藏。'
                : '当前分组下暂无节点。'}
        </div>
      ) : (
        <div className="grid min-w-0 grid-cols-1 gap-2.5 md:grid-cols-2">
          {filteredNodes.map((node) => {
            const active = node.id === selectedNodeId
            const isRowTesting = testingNodeId === node.id
            const override = nodeOverrides?.[node.subscriptionId ?? '']?.[node.id]
            const overridden = Boolean(override && Object.keys(override).length > 0)
            const groupLabel =
              (node.subscriptionId ? subNameById.get(node.subscriptionId) : '') || node.groupName

            return (
              <div
                key={node.id}
                role="button"
                tabIndex={0}
                aria-pressed={active}
                aria-label={`选择节点 ${node.name}`}
                onClick={() => onSelect(node.id)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault()
                    onSelect(node.id)
                  }
                }}
                className={`group relative flex min-w-0 cursor-pointer items-center justify-between gap-3 rounded-[12px] border-[1.5px] px-4 py-3.5 transition hover:border-[var(--eb-border-strong)] hover:bg-[var(--eb-surface-hover)] ${
                  active ? 'eb-selected-card' : ''
                }`}
                style={
                  active
                    ? undefined
                    : {
                        background: 'var(--eb-surface-2)',
                        borderColor: 'var(--eb-border)',
                      }
                }
              >
                {active && (
                  <span
                    className="pointer-events-none absolute -right-[1px] -top-[1px] rounded-bl-[8px] rounded-tr-[10.5px] px-2 py-0.5 text-[10.5px] font-bold"
                    style={{ background: 'var(--eb-act-bg)', color: 'var(--eb-act-ink)' }}
                  >
                    使用中
                  </span>
                )}

                <div className="flex min-w-0 items-center gap-3">
                  <div className="eb-flag">{nodeRegionCode(node.name, node.protocol)}</div>
                  <div className="min-w-0">
                    <div
                      className="block max-w-full truncate text-left text-[13px] font-semibold"
                      style={{ color: 'var(--eb-ink)' }}
                    >
                      {node.name}
                    </div>
                    <div
                      className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]"
                      style={{ color: 'var(--eb-ink-muted)' }}
                    >
                      <span
                        className="rounded px-1.5 py-0.5 font-mono text-[10.5px] font-semibold uppercase"
                        style={{ background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }}
                      >
                        {node.protocol}
                      </span>
                      {overridden && (
                        <span
                          className="rounded px-1.5 py-0.5 text-[11px] font-medium"
                          style={{
                            background: 'var(--eb-surface-3)',
                            color: 'var(--eb-ink-sub)',
                            boxShadow: 'var(--eb-ring)',
                          }}
                          title="已使用自定义节点配置"
                        >
                          已改
                        </span>
                      )}
                      {groupLabel && effectiveGroupId === 'all' && (
                        <span className="inline-flex items-center gap-0.5">
                          <Folder className="h-2.5 w-2.5" />
                          {groupLabel}
                        </span>
                      )}
                      <span className="truncate font-mono">
                        {node.server}:{node.port}
                      </span>
                    </div>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2.5">
                  <div className="text-right">
                    <div
                      className="inline-flex items-center gap-1.5 font-mono text-[12.5px] font-bold tabular-nums"
                      style={{ color: 'var(--eb-ink)' }}
                    >
                      <span
                        className="inline-block size-1.5 rounded-full"
                        style={{ background: latencyDotColor(node.latencyMs) }}
                      />
                      {isRowTesting ? '测速中…' : latencyText(node.latencyMs)}
                    </div>
                    <div
                      className="mt-0.5 font-mono text-[11px] tabular-nums"
                      style={{ color: 'var(--eb-ink-muted)' }}
                    >
                      {isRowTesting ? '…' : speedText(node.speedBps)}
                    </div>
                  </div>

                  <div
                    className="flex items-center gap-0.5"
                    onClick={(e) => e.stopPropagation()}
                    onKeyDown={(e) => e.stopPropagation()}
                  >
                    <button
                      type="button"
                      onClick={() => void onTogglePin(node.id)}
                      title={node.pinned ? '取消收藏置顶' : '收藏并置顶该节点'}
                      aria-label={node.pinned ? '取消收藏置顶' : '收藏并置顶该节点'}
                      className={iconHit}
                      style={{
                        color: node.pinned ? 'var(--eb-warn)' : 'var(--eb-ink-muted)',
                      }}
                    >
                      <Star className={`h-3.5 w-3.5 ${node.pinned ? 'fill-current' : ''}`} />
                    </button>
                    <button
                      type="button"
                      disabled={testing || isRowTesting}
                      onClick={() => onTestSingle(node.id)}
                      title="单独测试该节点的延迟与真实下载网速"
                      aria-label="单独测试该节点的延迟与真实下载网速"
                      className={`${iconHit} disabled:opacity-40`}
                      style={{ color: 'var(--eb-ink-muted)' }}
                    >
                      <Gauge className={`h-3.5 w-3.5 ${isRowTesting ? 'animate-spin' : ''}`} />
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setEditingSubId(null)
                        setEditingNodeId(node.id)
                      }}
                      title="编辑节点配置"
                      aria-label="编辑节点配置"
                      className={iconHit}
                      style={{ color: 'var(--eb-ink-sub)' }}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => onDelete(node.id)}
                      title="删除节点"
                      aria-label="删除节点"
                      className={`${iconHit} opacity-40 group-hover:opacity-75 hover:!opacity-100 hover:bg-[var(--eb-danger-soft)] hover:text-[var(--eb-danger-ink)]`}
                      style={{ color: 'var(--eb-ink-muted)' }}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
      {editingNode && (
        <NodeEditDialog
          key={editingNode.id}
          node={editingNode}
          base={baseValues?.[editingNode.id]}
          override={editingNodeOverride}
          groupLabel={
            (editingNode.subscriptionId ? subNameById.get(editingNode.subscriptionId) : '') ||
            editingNode.groupName ||
            ''
          }
          activeConnected={Boolean(connected && activeNodeId === editingNode.id)}
          onClose={() => setEditingNodeId(null)}
          onSave={async (patch) => {
            await onUpdateNodeOverride(editingNode.id, patch)
          }}
          onReset={async () => {
            await onResetNodeOverride(editingNode.id)
          }}
        />
      )}
    </div>
  )
}
