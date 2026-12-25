import { useState } from 'react'
import { X } from 'lucide-react'
import { displayError } from '../lib/safety'
import type { NodeBaseValues, NodeItem, NodeOverride, NodeOverridePatch } from '../types'

interface Props {
  node: NodeItem
  base?: NodeBaseValues
  override?: NodeOverride
  groupLabel?: string
  activeConnected: boolean
  onClose: () => void
  onSave: (patch: NodeOverridePatch) => Promise<void>
  onReset: () => Promise<void>
}

interface Draft {
  name: string
  server: string
  port: string
  sni: string
  host: string
}

function supportsSNI(node: NodeItem): boolean {
  const protocol = (node.protocol || '').toLowerCase()
  return Boolean(node.tls) || protocol === 'trojan' || protocol === 'hysteria2'
}

function supportsHost(node: NodeItem): boolean {
  const network = (node.network || '').toLowerCase()
  if (node.host) return true
  return ['ws', 'http', 'h2', 'httpupgrade', 'grpc'].includes(network)
}

function trimControlFree(value: string): boolean {
  return !/[\u0000-\u001f\u007f]/.test(value)
}

function validHostLike(value: string): boolean {
  const v = value.trim()
  if (!v || v.length > 253 || /\s/.test(v) || /[/\\?#@]/.test(v)) return false
  if (/^\[[0-9a-fA-F:]+\]$/.test(v)) return true
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(v)) {
    return v.split('.').every(part => Number(part) >= 0 && Number(part) <= 255)
  }
  if (/^[0-9a-fA-F:]+$/.test(v) && v.includes(':')) return true
  const trimmed = v.endsWith('.') ? v.slice(0, -1) : v
  if (!trimmed) return false
  return trimmed.split('.').every(label =>
    label.length > 0 && label.length <= 63 &&
    !label.startsWith('-') && !label.endsWith('-') &&
    /^[a-zA-Z0-9-]+$/.test(label),
  )
}

function validTransportHost(value: string): boolean {
  const v = value.trim()
  if (!v) return true
  if (/\s/.test(v) || /[/\\?#@]/.test(v)) return false
  if (/^\[[0-9a-fA-F:]+\](:\d{1,5})?$/.test(v)) {
    const idx = v.lastIndexOf(':')
    if (idx > 0 && v.endsWith(']') === false) {
      const port = Number(v.slice(idx + 1))
      return port >= 1 && port <= 65535
    }
    return true
  }
  if (v.includes(':') && v.split(':').length === 2) {
    const [host, portText] = v.split(':')
    const port = Number(portText)
    return validHostLike(host) && Number.isInteger(port) && port >= 1 && port <= 65535
  }
  return validHostLike(v)
}

function sameValue(a: string, b: string): boolean {
  return a.trim() === b.trim()
}

export function NodeEditDialog({
  node,
  base,
  override,
  groupLabel,
  activeConnected,
  onClose,
  onSave,
  onReset,
}: Props) {
  const fallbackBase: NodeBaseValues = base ?? {
    name: node.name,
    server: node.server,
    port: node.port,
    sni: node.sni ?? '',
    host: node.host ?? '',
  }
  const baseValues: NodeBaseValues = {
    name: fallbackBase.name ?? '',
    server: fallbackBase.server ?? '',
    port: fallbackBase.port ?? 0,
    sni: fallbackBase.sni ?? '',
    host: fallbackBase.host ?? '',
  }
  const [draft, setDraft] = useState<Draft>(() => ({
    name: node.name,
    server: node.server,
    port: String(node.port),
    sni: node.sni ?? '',
    host: node.host ?? '',
  }))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  const hasOverride = Boolean(override && Object.keys(override).length > 0)
  const showSni = supportsSNI(node)
  const showHost = supportsHost(node)
  const protocol = (node.protocol || '').toLowerCase()

  const validate = (): string => {
    const name = draft.name.trim()
    if (!name) return '节点名称不能为空'
    if ([...name].length > 120 || !trimControlFree(name)) return '节点名称过长或包含无效字符'
    const server = draft.server.trim()
    if (!server) return '服务器地址不能为空'
    if (!validHostLike(server)) return '服务器地址格式无效'
    const port = Number(draft.port.trim())
    if (!draft.port.trim() || !Number.isInteger(port) || port < 1 || port > 65535) return '端口必须在 1-65535 之间'
    if (showSni) {
      const sni = draft.sni.trim()
      if (sni && (!validHostLike(sni) || !trimControlFree(sni))) return 'TLS 伪装域名（SNI）格式无效'
    }
    if (showHost) {
      const host = draft.host.trim()
      if (host && (!validTransportHost(host) || !trimControlFree(host))) return '传输 Host 格式无效'
    }
    return ''
  }

  const buildPatch = (): NodeOverridePatch => {
    const patch: NodeOverridePatch = {}
    const currentName = (node.name ?? '').trim()
    const currentServer = (node.server ?? '').trim()
    const currentPort = String(node.port)
    const currentSni = (node.sni ?? '').trim()
    const currentHost = (node.host ?? '').trim()

    if (!sameValue(draft.name, currentName)) {
      patch.name = sameValue(draft.name, baseValues.name) ? null : draft.name.trim()
    }
    if (!sameValue(draft.server, currentServer)) {
      patch.server = sameValue(draft.server, baseValues.server) ? null : draft.server.trim()
    }
    if (draft.port.trim() !== currentPort) {
      patch.port = draft.port.trim() === String(baseValues.port) ? null : Number(draft.port.trim())
    }
    if (showSni && draft.sni.trim() !== currentSni) {
      patch.sni = draft.sni.trim() === (baseValues.sni ?? '').trim() ? null : draft.sni.trim()
    }
    if (showHost && draft.host.trim() !== currentHost) {
      patch.host = draft.host.trim() === (baseValues.host ?? '').trim() ? null : draft.host.trim()
    }
    return patch
  }

  const save = async () => {
    if (saving) return
    const message = validate()
    if (message) {
      setError(message)
      return
    }
    const patch = buildPatch()
    if (Object.keys(patch).length === 0) {
      onClose()
      return
    }
    setSaving(true)
    setError('')
    try {
      await onSave(patch)
      onClose()
    } catch (err) {
      setError(displayError(err))
    } finally {
      setSaving(false)
    }
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    await save()
  }

  const resetAll = async () => {
    if (saving) return
    setSaving(true)
    setError('')
    try {
      await onReset()
      onClose()
    } catch (err) {
      setError(displayError(err))
    } finally {
      setSaving(false)
    }
  }

  const serverChanged = !sameValue(draft.server, baseValues.server)

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="编辑节点配置"
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
    >
      <form
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => void submit(event)}
        className="max-h-[calc(100vh-2rem)] w-full max-w-md overflow-y-auto rounded-2xl border p-5 shadow-2xl"
        style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)', color: 'var(--eb-ink)' }}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-sm font-bold" style={{ color: 'var(--eb-ink)' }}>
              编辑节点配置
            </h2>
            <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span
                className="rounded px-1.5 py-0.5 font-mono font-semibold uppercase"
                style={{ background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }}
              >
                {protocol || 'node'}
              </span>
              {groupLabel && (
                <span className="truncate" style={{ color: 'var(--eb-ink-sub)' }}>
                  {groupLabel}
                </span>
              )}
              {hasOverride && (
                <span
                  className="rounded px-1.5 py-0.5 text-[11px] font-medium"
                  style={{ background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)', boxShadow: 'var(--eb-ring)' }}
                >
                  已改
                </span>
              )}
            </div>
          </div>
          <button
            type="button"
            data-dismiss
            onClick={onClose}
            title="关闭"
            aria-label="关闭"
            className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
            style={{ color: 'var(--eb-ink-sub)' }}
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 space-y-3">
          <div>
            <label htmlFor="node-edit-name" className="block text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
              节点名称
            </label>
            <input
              id="node-edit-name"
              aria-label="节点名称"
              value={draft.name}
              onChange={(event) => setDraft(prev => ({ ...prev, name: event.target.value }))}
              className="eb-inp mt-1.5 w-full"
              autoComplete="off"
              spellCheck={false}
            />
            <p className="mt-1 text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
              原订阅值：{baseValues.name || '—'}
            </p>
          </div>

          <div>
            <div className="flex items-center justify-between gap-2">
              <label htmlFor="node-edit-server" className="block text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
                服务器地址 / 优选域名或 IP
              </label>
              <button
                type="button"
                disabled={saving || !serverChanged}
                onClick={() => setDraft(prev => ({ ...prev, server: baseValues.server }))}
                title="恢复服务器地址原值"
                aria-label="恢复服务器地址原值"
                className="eb-link-clean text-[11px] disabled:opacity-40"
              >
                还原
              </button>
            </div>
            <input
              id="node-edit-server"
              aria-label="服务器地址 / 优选域名或 IP"
              value={draft.server}
              onChange={(event) => setDraft(prev => ({ ...prev, server: event.target.value }))}
              className="eb-inp mt-1.5 w-full font-mono"
              autoComplete="off"
              spellCheck={false}
            />
            <p className="mt-1 break-all text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
              原订阅值：{baseValues.server || '—'}
            </p>
          </div>

          <div>
            <label htmlFor="node-edit-port" className="block text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
              端口
            </label>
            <input
              id="node-edit-port"
              aria-label="端口"
              type="number"
              min={1}
              max={65535}
              value={draft.port}
              onChange={(event) => setDraft(prev => ({ ...prev, port: event.target.value }))}
              className="eb-inp mt-1.5 w-full font-mono"
            />
            <p className="mt-1 text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
              原订阅值：{baseValues.port || '—'}
            </p>
          </div>

          {showSni && (
            <div>
              <label htmlFor="node-edit-sni" className="block text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
                TLS 伪装域名（SNI）
              </label>
              <input
                id="node-edit-sni"
                aria-label="TLS 伪装域名（SNI）"
                value={draft.sni}
                onChange={(event) => setDraft(prev => ({ ...prev, sni: event.target.value }))}
                placeholder="留空表示不发送 SNI"
                className="eb-inp mt-1.5 w-full font-mono"
                autoComplete="off"
                spellCheck={false}
              />
              <p className="mt-1 break-all text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                原订阅值：{baseValues.sni || '未设置'}
              </p>
            </div>
          )}

          {showHost && (
            <div>
              <label htmlFor="node-edit-host" className="block text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
                传输 Host
              </label>
              <input
                id="node-edit-host"
                aria-label="传输 Host"
                value={draft.host}
                onChange={(event) => setDraft(prev => ({ ...prev, host: event.target.value }))}
                placeholder="留空表示不覆盖传输 Host"
                className="eb-inp mt-1.5 w-full font-mono"
                autoComplete="off"
                spellCheck={false}
              />
              <p className="mt-1 break-all text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                原订阅值：{baseValues.host || '未设置'}
              </p>
            </div>
          )}
        </div>

        {activeConnected && (
          <p
            role="status"
            className="mt-3 rounded-lg border px-3 py-2 text-[11.5px] leading-relaxed"
            style={{ background: 'var(--eb-surface-2)', borderColor: 'var(--eb-border)', color: 'var(--eb-ink-sub)' }}
          >
            修改地址/端口/SNI/Host 保存后将自动重连生效
          </p>
        )}

        {error && (
          <p role="alert" className="mt-3 text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
            {error}
          </p>
        )}

        <div
          className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t pt-3.5"
          style={{ borderColor: 'var(--eb-border)' }}
        >
          <div>
            {hasOverride && (
              <button
                type="button"
                disabled={saving}
                onClick={() => void resetAll()}
                className="eb-btn-ghost"
              >
                恢复订阅原值
              </button>
            )}
          </div>
          <div className="ml-auto flex items-center gap-2">
            <button type="button" disabled={saving} onClick={onClose} className="eb-btn-ghost">
              取消
            </button>
            <button type="button" disabled={saving} onClick={() => void save()} className="eb-btn-solid">
              {saving ? '保存中…' : '保存'}
            </button>
          </div>
        </div>
      </form>
    </div>
  )
}
