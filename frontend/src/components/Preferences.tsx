import { useEffect, useState } from 'react'
import { getWailsApp } from '../lib/bridge'
import { readHideNormalStatus, subscribeHideNormalStatus, writeHideNormalStatus } from '../lib/sidebarPrefs'
import {
  normalizeAccentColor,
  type AccentColor,
  type AppSettings,
  type BackupOperationResult,
  type BackupPreviewResult,
  type HotkeySettings,
  type HotkeyStatusResult,
} from '../types'

const accents: Record<AccentColor, string> = {
  swiss: '瑞士墨白',
  glacier: '冰川极光',
  emerald: '松雾青瓷',
}
const motions = { system: '跟随系统', on: '开启', off: '关闭' } as const

export function Appearance({
  settings,
  patch,
}: {
  settings: AppSettings
  patch: (p: Partial<AppSettings>) => void
}) {
  const activeAccent = normalizeAccentColor(settings.accentColor)
  const activeMotion = settings.reducedMotion || 'system'
  const [hideNormal, setHideNormal] = useState(readHideNormalStatus)
  const showNormal = !hideNormal

  useEffect(() => subscribeHideNormalStatus(() => setHideNormal(readHideNormalStatus())), [])

  const toggleShowNormal = () => {
    writeHideNormalStatus(!hideNormal)
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="eb-set-row">
        <div>
          <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
            界面强调色
          </div>
          <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
            选择喜欢的界面配色，浅色与深色自动适配
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="界面强调色">
          {(Object.keys(accents) as AccentColor[]).map((color) => {
            const selected = activeAccent === color
            return (
              <button
                key={color}
                type="button"
                data-swatch={color}
                aria-pressed={selected}
                onClick={() => patch({ accentColor: color })}
                className={`eb-choice rounded-full ${selected ? 'eb-selected' : ''}`}
                style={{ borderRadius: '999px', padding: '5px 11px', fontSize: '11.5px' }}
              >
                <span
                  aria-hidden="true"
                  className="inline-block size-2 rounded-full"
                  style={{
                    background: 'var(--eb-swatch)',
                    boxShadow: selected && color === 'swiss' ? '0 0 0 1px currentColor' : undefined,
                  }}
                />
                {accents[color]}
              </button>
            )
          })}
        </div>
      </div>

      <div className="eb-set-row">
        <div>
          <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
            减少动态效果
          </div>
          <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
            关闭波纹扩散与过渡动画，适合低功耗或无障碍场景
          </div>
        </div>
        <div className="eb-seg" role="group" aria-label="减少动态效果">
          {(Object.keys(motions) as (keyof typeof motions)[]).map((mode) => (
            <button
              key={mode}
              type="button"
              aria-pressed={activeMotion === mode}
              onClick={() => patch({ reducedMotion: mode })}
            >
              {motions[mode]}
            </button>
          ))}
        </div>
      </div>

      <label className="eb-set-row cursor-pointer">
        <div>
          <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
            显示正常连接状态
          </div>
          <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
            关闭后侧栏隐藏已连接或待机状态，异常始终显示
          </div>
        </div>
        <input
          type="checkbox"
          checked={showNormal}
          onChange={toggleShowNormal}
          className="eb-switch-input"
          aria-label="显示正常连接状态"
        />
      </label>
    </div>
  )
}

const labels: Record<keyof HotkeySettings, { title: string; desc: string }> = {
  toggleConnect: {
    title: '开关代理连接',
    desc: '任意前台窗口均可快速切换保护开关',
  },
  cycleRoutingMode: {
    title: '循环切换分流模式',
    desc: '在智能分流、全局代理、仅直连间快速切换',
  },
}

export function Hotkeys() {
  const app = getWailsApp()
  const [status, setStatus] = useState<HotkeyStatusResult>()
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [record, setRecord] = useState('')

  useEffect(() => {
    app?.GetHotkeyStatus?.().then(setStatus, () => setError('快捷键状态读取失败'))
  }, [app])

  async function update(action: keyof HotkeySettings, value: string) {
    if (!status || !app?.UpdateHotkeys || saving) return
    setSaving(true)
    setError('')
    try {
      setStatus(
        await app.UpdateHotkeys({
          toggleConnect: status.toggleConnect.accelerator,
          cycleRoutingMode: status.cycleRoutingMode.accelerator,
          [action]: value,
        }),
      )
    } catch {
      setError('快捷键保存失败')
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="eb-set-sec">
      <div className="eb-set-title">
        <span>全局快捷键</span>
        <span className="text-[11.5px] font-normal" style={{ color: 'var(--eb-ink-muted)' }}>
          {status?.supported ? '点击输入框录制组合键' : '系统级注册'}
        </span>
      </div>
      {error && (
        <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
          {error}
        </p>
      )}
      {status?.supported ? (
        <div className="flex flex-col gap-3">
          {(Object.keys(labels) as (keyof HotkeySettings)[]).map((action) => (
            <div key={action} className="eb-set-row">
              <div>
                <label
                  htmlFor={action}
                  className="block text-[13px] font-medium"
                  style={{ color: 'var(--eb-ink)' }}
                >
                  {labels[action].title}
                </label>
                <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
                  {labels[action].desc}
                </div>
                {status[action].error && (
                  <p role="alert" className="mt-1 text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
                    {status[action].error}
                    {status[action].registered && '，原快捷键仍然有效'}
                  </p>
                )}
              </div>
              <div className="flex items-center gap-2">
                <input
                  id={action}
                  className="eb-inp w-40 font-mono text-center"
                  style={{ height: '32px', fontSize: '12px' }}
                  readOnly
                  disabled={saving}
                  value={record === action ? '请按组合键…' : status[action].accelerator || '未设置'}
                  onFocus={() => setRecord(action)}
                  onBlur={() => setRecord('')}
                  onKeyDown={(e) => {
                    if (e.key === 'Tab') return
                    e.preventDefault()
                    if (e.key === 'Escape') {
                      e.currentTarget.blur()
                      return
                    }
                    if (!/^[a-z0-9]$/i.test(e.key) || !(e.ctrlKey || e.altKey || e.shiftKey || e.metaKey)) return
                    e.currentTarget.blur()
                    void update(
                      action,
                      [
                        e.ctrlKey && 'Ctrl',
                        e.altKey && 'Alt',
                        e.shiftKey && 'Shift',
                        e.metaKey && 'Win',
                        e.key.toUpperCase(),
                      ]
                        .filter(Boolean)
                        .join('+'),
                    )
                  }}
                />
                <button
                  type="button"
                  className="eb-btn-ghost"
                  style={{ padding: '5px 10px' }}
                  disabled={saving}
                  onClick={() => void update(action, '')}
                >
                  清除
                </button>
              </div>
            </div>
          ))}
        </div>
      ) : (
        !error && (
          <p className="text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
            全局快捷键仅支持 Windows。macOS 可使用菜单栏开关代理。
          </p>
        )
      )}
    </section>
  )
}

export type Restore = (path: string, mode: 'full' | 'rules_only') => Promise<BackupOperationResult>

export function Backup({ disabled, restore }: { disabled: boolean; restore: Restore }) {
  const app = getWailsApp()
  const [history, setHistory] = useState(true)
  const [exporting, setExporting] = useState(false)
  const [preview, setPreview] = useState<BackupPreviewResult>()
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const template = preview?.mode === 'sanitized_template'

  async function run(which: 'full' | 'sanitized_template' | 'preview' | 'restore') {
    if (busy) return
    setBusy(true)
    setNotice('')
    try {
      if (which === 'preview') {
        const summary = await app?.PickAndPreviewBackup?.()
        if (summary?.cancelled) return
        if (!summary?.valid || !summary.filePath || !summary.mode) {
          setNotice(summary?.error || '备份无效，请选择兼容的文件')
        } else {
          setPreview(summary)
        }
        return
      }
      const result =
        which === 'restore' && preview?.filePath
          ? await restore(preview.filePath, template ? 'rules_only' : 'full')
          : which !== 'restore' &&
            (await app?.ExportBackup?.({
              mode: which,
              includeTrafficHistory: which === 'full' && history,
            }))
      if (!result) throw Error()
      if (result.cancelled) return
      setNotice(
        (result.message || (result.success ? '操作完成' : '操作失败')) +
          (result.requiresReconnect ? '。当前连接保持不变，请手动重连使配置生效。' : '') +
          (result.rollbackBackupPath ? ' 恢复前副本已保存为 state.json.pre-restore.bak。' : ''),
      )
    } catch {
      setNotice('备份操作未完成，请检查文件和目录权限')
    } finally {
      setBusy(false)
      setExporting(false)
      if (which !== 'preview') setPreview(undefined)
    }
  }

  return (
    <div className="eb-set-row">
      <div className="min-w-0 flex-1">
        <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
          导出备份与从本地恢复
        </div>
        <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
          完整备份包含节点凭据请勿公开分享；脱敏模板仅含规则与非敏感设置，恢复前自动生成回滚点
        </div>
        {notice && (
          <p role="status" className="mt-1.5 text-xs font-medium" style={{ color: 'var(--eb-ink)' }}>
            {notice}
          </p>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={busy}
          className="eb-btn-ghost"
          onClick={() => setExporting(true)}
        >
          导出完整备份
        </button>
        <button
          type="button"
          disabled={busy}
          className="eb-btn-ghost"
          onClick={() => void run('sanitized_template')}
        >
          导出脱敏模板
        </button>
        <button
          type="button"
          disabled={busy || disabled}
          className="eb-btn-ghost"
          onClick={() => void run('preview')}
        >
          从备份恢复
        </button>
      </div>

      {(exporting || preview) && (
        <div className="fixed inset-0 z-50 grid place-items-center bg-black/45 p-6 backdrop-blur-xs">
          <section
            className="w-full max-w-md space-y-3 rounded-2xl border p-5 text-xs shadow-2xl"
            style={{
              background: 'var(--eb-surface)',
              borderColor: 'var(--eb-border-strong)',
              color: 'var(--eb-ink-sub)',
            }}
            role="dialog"
            aria-modal="true"
            aria-label={exporting ? '导出完整备份' : '恢复预览'}
          >
            {preview ? (
              <>
                <h2 className="text-sm font-bold" style={{ color: 'var(--eb-ink)' }}>
                  恢复预览
                </h2>
                <p className="font-mono">
                  {preview.appVersion} · {preview.exportedAt} · {template ? '脱敏模板' : '完整备份'}
                </p>
                <p style={{ color: 'var(--eb-ink)' }}>
                  订阅 {preview.subscriptionCount} · 节点 {preview.nodeCount} · 自定义规则{' '}
                  {preview.customRuleCount} · 流量 {preview.trafficDayCount} 天
                </p>
                <p>
                  {template
                    ? '仅可导入分流规则，将覆盖当前分流配置，保留现有节点。'
                    : '将替换当前配置和历史，保留本机内核路径与协议关联。仅恢复可信文件。'}
                </p>
                <p>恢复前会自动保存副本。已连接时需手动重连。</p>
              </>
            ) : (
              <>
                <h2 className="text-sm font-bold" style={{ color: 'var(--eb-ink)' }}>
                  导出完整备份
                </h2>
                <p>完整备份包含订阅链接与节点凭据，请勿公开分享。</p>
                <label className="flex cursor-pointer items-center gap-2.5 pt-1" style={{ color: 'var(--eb-ink)' }}>
                  <input
                    type="checkbox"
                    checked={history}
                    onChange={(e) => setHistory(e.target.checked)}
                    className="h-4 w-4"
                  />
                  包含历史流量统计
                </label>
              </>
            )}
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                data-dismiss
                autoFocus
                className="eb-btn-ghost"
                disabled={busy}
                onClick={() => {
                  setPreview(undefined)
                  setExporting(false)
                }}
              >
                取消
              </button>
              <button
                type="button"
                className="eb-btn-solid"
                disabled={busy}
                onClick={() => void run(exporting ? 'full' : 'restore')}
              >
                {exporting ? '确认导出' : template ? '确认导入规则' : '确认恢复'}
              </button>
            </div>
          </section>
        </div>
      )}
    </div>
  )
}
