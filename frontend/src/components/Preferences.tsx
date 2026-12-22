import { useEffect, useState } from 'react'
import { getWailsApp } from '../lib/bridge'
import type { AppSettings, BackupOperationResult, BackupPreviewResult, HotkeySettings, HotkeyStatusResult } from '../types'

const accents = { emerald: '鼠尾草绿', sky: '晴空蓝', indigo: '靛紫', amber: '琥珀橙', rose: '珊瑚红' } as const
const motions = { system: '跟随系统', on: '开启', off: '关闭' }
export function Appearance({ settings, patch }: {settings: AppSettings; patch: (p: Partial<AppSettings>) => void}) {
  return <div className="space-y-3 text-xs">
    <div className="eb-row"><strong>强调色</strong>
      {(Object.keys(accents) as (keyof typeof accents)[]).map(color => <button key={color} data-swatch={color}
        className="eb-choice" onClick={() => patch({ accentColor: color })} aria-pressed={(settings.accentColor || 'emerald') === color}>
        <span className="mr-1 inline-block size-2.5 rounded-full bg-[var(--eb-accent)]" />{accents[color]}
      </button>)}
    </div>
    <div className="eb-row"><strong>减少动态效果</strong>
      {(Object.keys(motions) as (keyof typeof motions)[]).map(mode => <button key={mode}
        className="eb-choice" aria-pressed={(settings.reducedMotion || 'system') === mode}
        onClick={() => patch({ reducedMotion: mode })}>{motions[mode]}</button>)}
    </div>
  </div>
}
const labels = { toggleConnect: '开关代理连接', cycleRoutingMode: '循环切换分流模式' }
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
      setStatus(await app.UpdateHotkeys({
        toggleConnect: status.toggleConnect.accelerator,
        cycleRoutingMode: status.cycleRoutingMode.accelerator,
        [action]: value,
      }))
    } catch { setError('快捷键保存失败') }
    finally { setSaving(false) }
  }
  return <section className="eb-panel">
    <h2>快捷键</h2>
    {error && <p role="alert">{error}</p>}
    {status?.supported ? <>
      <p>点击输入框，按 Ctrl、Alt、Shift 或 Win 与字母或数字的组合键。</p>
      {(Object.keys(labels) as (keyof HotkeySettings)[]).map(action => <div key={action}>
        <div className="eb-row">
          <label htmlFor={action}>{labels[action]}</label>
          <input id={action} className="ml-auto w-44 border border-slate-400/60 p-2" readOnly disabled={saving}
            value={record === action ? '请按组合键…' : status[action].accelerator || '未设置'}
            onFocus={() => setRecord(action)} onBlur={() => setRecord('')}
            onKeyDown={e => {
              if (e.key === 'Tab') return
              e.preventDefault()
              if (e.key === 'Escape') { e.currentTarget.blur(); return }
              if (!/^[a-z0-9]$/i.test(e.key) || !(e.ctrlKey || e.altKey || e.shiftKey || e.metaKey)) return
              e.currentTarget.blur()
              void update(action, [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win', e.key.toUpperCase()].filter(Boolean).join('+'))
            }} />
          <button className="eb-choice" disabled={saving} onClick={() => void update(action, '')}>清除</button>
        </div>
        {status[action].error && <p role="alert">{status[action].error}{status[action].registered && '，原快捷键仍然有效'}</p>}
      </div>)}
    </> : !error && <p>全局快捷键仅支持 Windows。macOS 可使用菜单栏开关代理。</p>}
  </section>
}

export type Restore = (path: string, mode: 'full' | 'rules_only') => Promise<BackupOperationResult>
export function Backup({disabled, restore}: {disabled: boolean; restore: Restore}) {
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
        if (!summary?.valid || !summary.filePath || !summary.mode) setNotice(summary?.error || '备份无效，请选择兼容的文件')
        else setPreview(summary)
        return
      }
      const result = which === 'restore' && preview?.filePath
        ? await restore(preview.filePath, template ? 'rules_only' : 'full')
        : which !== 'restore' && await app?.ExportBackup?.({mode: which, includeTrafficHistory: which === 'full' && history})
      if (!result) throw Error()
      if (result.cancelled) return
      setNotice((result.message || (result.success ? '操作完成' : '操作失败')) +
        (result.requiresReconnect ? '。当前连接保持不变，请手动重连使配置生效。' : '') +
        (result.rollbackBackupPath ? ' 恢复前副本已保存为 state.json.pre-restore.bak。' : ''))
    } catch { setNotice('备份操作未完成，请检查文件和目录权限') }
    finally { setBusy(false); setExporting(false); if (which !== 'preview') setPreview(undefined) }
  }
  return <section className="eb-panel">
    <h2>备份与恢复</h2>
    <p>完整备份包含订阅链接与节点凭据，请勿公开分享。脱敏模板仅含可分享的规则和非敏感设置，会略过备注和可疑内容。</p>
    <div className="eb-row">
      <button disabled={busy} className="eb-primary" onClick={() => setExporting(true)}>导出完整备份</button>
      <button disabled={busy} className="eb-choice" onClick={() => void run('sanitized_template')}>导出脱敏模板</button>
      <button disabled={busy || disabled} className="eb-choice" onClick={() => void run('preview')}>从备份恢复</button>
    </div>
    {notice && <p role="status">{notice}</p>}
    {(exporting || preview) && <div className="fixed inset-0 z-50 grid place-items-center bg-black/45 p-6">
      <section className="eb-panel w-full max-w-md" role="dialog" aria-modal="true" aria-label={exporting ? '导出完整备份' : '恢复预览'}>
        {preview ? <>
          <h2>恢复预览</h2>
          <p>{preview.appVersion} · {preview.exportedAt} · {template ? '脱敏模板' : '完整备份'}</p>
          <p>订阅 {preview.subscriptionCount} · 节点 {preview.nodeCount} · 自定义规则 {preview.customRuleCount} · 流量 {preview.trafficDayCount} 天</p>
          <p>{template ? '仅可导入分流规则，将覆盖当前分流配置，保留现有节点。' : '将替换当前配置和历史，保留本机内核路径与协议关联。仅恢复可信文件。'}</p>
          <p>恢复前会自动保存副本。已连接时需手动重连。</p>
        </> : <>
          <h2>导出完整备份</h2>
          <p>完整备份包含订阅链接与节点凭据，请勿公开分享。</p>
          <label className="eb-row"><input type="checkbox" checked={history} onChange={e => setHistory(e.target.checked)} />包含历史流量统计</label>
        </>}
        <div className="flex justify-end gap-2">
          <button data-dismiss autoFocus className="eb-choice" disabled={busy} onClick={() => { setPreview(undefined); setExporting(false) }}>取消</button>
          <button className="eb-primary" disabled={busy} onClick={() => void run(exporting ? 'full' : 'restore')}>{exporting ? '确认导出' : template ? '确认导入规则' : '确认恢复'}</button>
        </div>
      </section>
    </div>}
  </section>
}
