import { Appearance, Hotkeys, Backup, type Restore } from './Preferences'
import { DesktopSettings } from './DesktopFeatures'
import { useState } from 'react'
import { copyText, displayError, lanAddress, networkPatch } from '../lib/safety'
import {
  AlertTriangle,
  Check,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  FolderSync,
  LifeBuoy,
  Moon,
  RefreshCw,
  RotateCcw,
  Sun,
  X,
} from 'lucide-react'
import type { AppSettings, DataDirInfo, RuntimeStatus, UpdateProgress } from '../types'
import { formatBytes } from '../lib/format'

interface Props {
  restore: Restore
  settings: AppSettings
  status: RuntimeStatus
  dataDirInfo: DataDirInfo | null
  appVersion: string
  lanIp: string
  updateProgress: UpdateProgress
  checkingUpdate: boolean
  busy: boolean
  directoryNotice: string
  onRefreshState: () => Promise<void>
  onUpdateSettings: (patch: Partial<AppSettings>) => Promise<boolean>
  onInstallTunHelper: () => Promise<void>
  onUninstallTunHelper: () => Promise<void>
  onRelaunchAsAdmin: () => Promise<void>
  onEmergencyRecover: () => void
  onOpenDataDir: () => void
  onBrowseDataDir: () => Promise<string>
  onSwitchDataDir: (newDir: string, migrateData: boolean) => Promise<boolean>
  onResetDefaultDataDir: (migrateData: boolean) => Promise<boolean>
  onCheckForUpdate: () => Promise<void>
  onDownloadAndInstallUpdate: () => Promise<void>
  onOpenReleasePage: (url?: string) => Promise<void>
}

export function SettingsView({
  restore,
  busy,
  directoryNotice,
  settings,
  status,
  dataDirInfo,
  appVersion,
  lanIp,
  updateProgress,
  checkingUpdate,
  onRefreshState,
  onUpdateSettings,
  onInstallTunHelper,
  onUninstallTunHelper,
  onRelaunchAsAdmin,
  onEmergencyRecover,
  onOpenDataDir,
  onBrowseDataDir,
  onSwitchDataDir,
  onResetDefaultDataDir,
  onCheckForUpdate,
  onDownloadAndInstallUpdate,
  onOpenReleasePage,
}: Props) {
  const [pendingDir, setPendingDir] = useState<{
    targetDir: string
    isResetDefault: boolean
  } | null>(null)
  const [migrateData, setMigrateData] = useState(false)
  const [confirmedMigration, setConfirmedMigration] = useState(false)
  const [dirError, setDirError] = useState('')
  const [draft, setDraft] = useState<{ mixed?: string; api?: string; path?: string }>({})
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [copyFailed, setCopyFailed] = useState(false)
  const [switchingDir, setSwitchingDir] = useState(false)
  const [copiedLan, setCopiedLan] = useState(false)

  const mixed = draft.mixed ?? String(settings.mixedPort)
  const api = draft.api ?? String(settings.clashApiPort)
  const path = draft.path ?? settings.corePath ?? ''
  const dirty = Object.keys(draft).length > 0
  const address = busy ? '' : lanAddress(lanIp, settings, status)

  const saveNetwork = async () => {
    setSaving(true)
    setFormError('')
    try {
      const patch = networkPatch(mixed, api, path)
      if (await onUpdateSettings(patch)) setDraft({})
    } catch (error) {
      setFormError(displayError(error))
    } finally {
      setSaving(false)
    }
  }

  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent)
  const nativeSupported =
    isMac || /win/i.test(navigator.platform) || /Windows/i.test(navigator.userAgent)

  const handleCopyLan = async () => {
    if (!address) return
    setCopiedLan(false)
    setCopyFailed(false)
    try {
      await copyText(address)
      setCopiedLan(true)
      setTimeout(() => setCopiedLan(false), 1800)
    } catch {
      setCopyFailed(true)
    }
  }

  const patch = (partial: Partial<AppSettings>) => void onUpdateSettings(partial)

  const prepareDirectory = (targetDir: string, isResetDefault: boolean) => {
    setMigrateData(false)
    setConfirmedMigration(false)
    setDirError('')
    setPendingDir({ targetDir, isResetDefault })
  }

  const handlePickNewDir = async () => {
    setDirError('')
    try {
      const selected = await onBrowseDataDir()
      if (selected?.trim()) prepareDirectory(selected.trim(), false)
    } catch (err) {
      setDirError(displayError(err))
    }
  }

  const handleConfirmSwitch = async () => {
    if (!pendingDir || switchingDir || (migrateData && !confirmedMigration)) return
    setSwitchingDir(true)
    try {
      const committed = pendingDir.isResetDefault
        ? await onResetDefaultDataDir(migrateData)
        : await onSwitchDataDir(pendingDir.targetDir, migrateData)
      if (committed) {
        setPendingDir(null)
        setDraft({})
        setFormError('')
      }
    } finally {
      setSwitchingDir(false)
    }
  }

  const currentTheme = settings.theme === 'dark' ? 'dark' : 'light'
  const isUpdatingNow =
    updateProgress.status === 'downloading' ||
    updateProgress.status === 'verifying' ||
    updateProgress.status === 'installing' ||
    updateProgress.status === 'restarting'
  const updateInfo = updateProgress.info

  return (
    <div className="space-y-4">
      {/* 1. Software Update (GitHub Releases) */}
      <section className="eb-set-sec">
        <div className="eb-set-title">
          <div className="flex flex-wrap items-center gap-2">
            <span>软件更新（GitHub Releases）</span>
            <span className="eb-kbd rounded-full" style={{ borderRadius: '999px', padding: '1px 9px' }}>
              当前 {appVersion}
            </span>
            {updateProgress.status === 'up_to_date' && (
              <span
                className="rounded-full px-2 py-0.5 text-[11px] font-medium"
                style={{ background: 'var(--eb-live-soft)', color: 'var(--eb-live-ink)' }}
              >
                已是最新版本
              </span>
            )}
            {updateInfo?.hasUpdate && !isUpdatingNow && (
              <span
                className="rounded-full px-2 py-0.5 text-[11px] font-semibold"
                style={{ background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }}
              >
                发现新版本 {updateInfo.latestVersion}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={checkingUpdate || isUpdatingNow}
              onClick={() => void onCheckForUpdate()}
              className="eb-btn-ghost"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
              {checkingUpdate ? '正在检查...' : '检查更新'}
            </button>
            <button
              type="button"
              onClick={() => void onOpenReleasePage(updateInfo?.releaseUrl)}
              className="eb-btn-ghost"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              GitHub 发布页
            </button>
          </div>
        </div>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              启动时自动检查更新
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              开启代理后自动通过代理加速访问 GitHub，无代理时自动回退直连
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoCheckUpdate}
            onChange={(e) => patch({ autoCheckUpdate: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        {isUpdatingNow && (
          <div
            className="space-y-2 rounded-xl border p-3.5 text-xs"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div className="flex items-center justify-between font-medium" style={{ color: 'var(--eb-ink)' }}>
              <span>
                {!updateInfo?.sha256 && updateProgress.status === 'verifying'
                  ? '正在检查更新包，未提供 SHA-256 摘要'
                  : !updateInfo?.sha256 && updateProgress.status === 'installing'
                    ? '正在安装，未核对 SHA-256 摘要'
                    : updateProgress.message || '正在更新…'}
              </span>
              <span className="font-mono">
                {updateProgress.totalBytes > 0
                  ? `${formatBytes(updateProgress.downloadedBytes)} / ${formatBytes(updateProgress.totalBytes)} (${Math.round(updateProgress.percent)}%)`
                  : `${Math.round(updateProgress.percent)}%`}
              </span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ background: 'var(--eb-surface-3)' }}>
              <div
                className="h-full rounded-full transition-all duration-200"
                style={{
                  width: `${Math.max(4, Math.min(100, updateProgress.percent || 4))}%`,
                  background: 'var(--eb-down)',
                }}
              />
            </div>
          </div>
        )}

        {updateProgress.status === 'error' && updateProgress.error && (
          <div
            className="flex flex-wrap items-center justify-between gap-2 rounded-xl px-3.5 py-2.5 text-xs"
            style={{ background: 'var(--eb-danger-soft)', color: 'var(--eb-danger-ink, var(--eb-danger))' }}
          >
            <span>{displayError(updateProgress.error)}。请确认代理是否仍在运行。</span>
            <button
              type="button"
              onClick={() => void onOpenReleasePage(updateInfo?.releaseUrl)}
              className="eb-btn-ghost shrink-0"
              style={{ padding: '4px 10px', fontSize: '11px' }}
            >
              前往浏览器手动下载
            </button>
          </div>
        )}

        {updateInfo?.hasUpdate && (
          <div
            className="space-y-2.5 rounded-xl border p-3.5"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-sm font-semibold" style={{ color: 'var(--eb-ink)' }}>
                  {updateInfo.releaseName || `ElevenBox ${updateInfo.latestVersion}`}
                </div>
                <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: 'var(--eb-ink-sub)' }}>
                  <span className="font-mono">{updateInfo.latestVersion}</span>
                  {updateInfo.assetName && <span className="font-mono">· {updateInfo.assetName}</span>}
                  {updateInfo.assetSize > 0 && <span>· {formatBytes(updateInfo.assetSize)}</span>}
                  {updateInfo.publishedAt && <span>· {updateInfo.publishedAt.slice(0, 10)}</span>}
                  <span style={{ color: updateInfo.sha256 ? 'var(--eb-live-ink)' : 'var(--eb-warn-ink)' }}>
                    {updateInfo.sha256 ? '提供 SHA-256 摘要' : '未提供 SHA-256 摘要，建议前往发布页核实'}
                  </span>
                </div>
              </div>
              <button
                type="button"
                disabled={checkingUpdate || isUpdatingNow || !updateInfo.downloadUrl}
                onClick={() => {
                  if (
                    updateInfo.sha256 ||
                    window.confirm('未提供 SHA-256 摘要，无法核对下载文件的摘要。仍要继续更新吗？')
                  ) {
                    void onDownloadAndInstallUpdate()
                  }
                }}
                className="eb-btn-solid"
              >
                <Download className="h-3.5 w-3.5" />
                {isUpdatingNow
                  ? '正在更新中...'
                  : updateInfo.downloadUrl
                    ? '立即下载并自动更新'
                    : '无自动安装包，请访问发布页'}
              </button>
            </div>
            {updateInfo.releaseNotes && (
              <pre
                className="max-h-40 overflow-y-auto whitespace-pre-wrap rounded-lg border p-3 font-sans text-xs leading-relaxed"
                style={{
                  background: 'var(--eb-surface-2)',
                  borderColor: 'var(--eb-border)',
                  color: 'var(--eb-ink-sub)',
                }}
              >
                {updateInfo.releaseNotes}
              </pre>
            )}
          </div>
        )}
      </section>

      {/* 2. Appearance & Theme (3 Accents + Reduced Motion + Day/Night Dual Preview Cards) */}
      <section className="eb-set-sec">
        <div className="eb-set-title">
          <span>外观 · 界面主题</span>
        </div>

        <Appearance settings={settings} patch={patch} />

        <div className="grid grid-cols-1 gap-2.5 border-t pt-3 sm:grid-cols-2" style={{ borderColor: 'var(--eb-border)' }}>
          <button
            type="button"
            aria-pressed={currentTheme === 'light'}
            onClick={() => patch({ theme: 'light' })}
            className={`rounded-[12px] border-[1.5px] p-3.5 text-left transition ${
              currentTheme === 'light' ? 'eb-selected-card' : ''
            }`}
            style={
              currentTheme === 'light'
                ? undefined
                : { background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }
            }
          >
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-[13.5px] font-bold" style={{ color: 'var(--eb-ink)' }}>
                <Sun className="h-3.5 w-3.5" />
                白天模式
              </span>
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold"
                style={
                  currentTheme === 'light'
                    ? { background: 'var(--eb-act-bg)', color: 'var(--eb-act-ink)' }
                    : { background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }
                }
              >
                {currentTheme === 'light' ? '当前' : '切换'}
              </span>
            </div>
            <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--eb-ink-sub)' }}>
              纯净纸白配利落高对比层次，适合日间办公与长时阅读。
            </p>
          </button>

          <button
            type="button"
            aria-pressed={currentTheme === 'dark'}
            onClick={() => patch({ theme: 'dark' })}
            className={`rounded-[12px] border-[1.5px] p-3.5 text-left transition ${
              currentTheme === 'dark' ? 'eb-selected-card' : ''
            }`}
            style={
              currentTheme === 'dark'
                ? undefined
                : { background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }
            }
          >
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-[13.5px] font-bold" style={{ color: 'var(--eb-ink)' }}>
                <Moon className="h-3.5 w-3.5" />
                夜晚模式
              </span>
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold"
                style={
                  currentTheme === 'dark'
                    ? { background: 'var(--eb-act-bg)', color: 'var(--eb-act-ink)' }
                    : { background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }
                }
              >
                {currentTheme === 'dark' ? '当前' : '切换'}
              </span>
            </div>
            <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--eb-ink-sub)' }}>
              深邃石墨底配通透亮字，暗光环境下低眩光更护眼。
            </p>
          </button>
        </div>
      </section>

      {/* 3. One-Click Import URL Scheme Association */}
      <DesktopSettings refresh={onRefreshState} />

      {/* 4. Anti-disconnect Guard & TUN Safety Protection & Startup/Tray */}
      <section className="eb-set-sec">
        <div className="eb-set-title">
          <span>防断网护航 &amp; TUN 安全保护</span>
          <button type="button" onClick={onEmergencyRecover} className="eb-btn-danger">
            <LifeBuoy className="h-3.5 w-3.5" />
            一键网络急救
          </button>
        </div>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              启动后连通性健康自检
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              开启代理或 TUN 后自动探测网络是否真正畅通
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoHealthCheck}
            onChange={(e) => patch({ autoHealthCheck: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              自检失败自动回滚网络
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              连接自检失败时自动停止内核并恢复系统原网络配置
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoRollback}
            onChange={(e) => patch({ autoRollback: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer" style={{ flexWrap: 'nowrap' }}>
          <div style={{ minWidth: 0, flex: 1 }}>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              IPv6 处理模式
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              默认接管并拦截 IPv6 以防 GPT 地区报错且兼容纯 IPv4 节点；有纯 IPv6 节点可选双栈代理
            </div>
          </div>
          <select
            value={settings.ipv6Mode === 'proxy' || settings.ipv6Mode === 'off' ? settings.ipv6Mode : 'block'}
            onChange={(e) => patch({ ipv6Mode: e.target.value as AppSettings['ipv6Mode'] })}
            className="eb-sel"
            style={{ height: '32px', flexShrink: 0, maxWidth: '100%' }}
            aria-label="IPv6 处理模式"
          >
            <option value="block">防泄漏 · 仅走 IPv4（推荐）</option>
            <option value="proxy">双栈代理（支持纯 IPv6 节点）</option>
            <option value="off">关闭接管（纯 IPv4 兼容）</option>
          </select>
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              TUN 协议栈模式
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              {isMac ? '推荐 gvisor 或 mixed，macOS 下稳定低占用' : '推荐 gvisor，Windows 下兼容性最稳定'}
            </div>
          </div>
          <select
            value={settings.tunStack}
            onChange={(e) => patch({ tunStack: e.target.value as AppSettings['tunStack'] })}
            className="eb-sel"
            style={{ height: '32px' }}
          >
            <option value="gvisor">gvisor（推荐防断网）</option>
            <option value="mixed">mixed（均衡）</option>
            <option value="system">system（高性能）</option>
          </select>
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              自动优选最快节点
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              一键开启且未指定节点时自动测速选优
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoSelectBest}
            onChange={(e) => patch({ autoSelectBest: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              节点掉线自动故障转移（Auto-Failover）
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              后台每 45 秒轻量保活探测，连续 2 次不可达时自动切换至最快备用节点
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoFailover}
            onChange={(e) => patch({ autoFailover: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <div className="eb-set-row">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2 text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              <span>后台免密授权服务</span>
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold"
                style={
                  status.helperRunning
                    ? { background: 'var(--eb-live-soft)', color: 'var(--eb-live-ink)' }
                    : status.helperInstalled
                      ? { background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }
                      : { background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }
                }
              >
                {status.helperRunning ? '已启用 · 免密' : status.helperInstalled ? '需更新' : '未启用'}
              </span>
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              一次授权后，后续启动、系统代理与 TUN 互切及断开均无需再次输入系统密码。
            </div>
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {status.helperRunning || status.helperInstalled ? (
              <>
                <button
                  type="button"
                  disabled={busy || !nativeSupported}
                  onClick={() => void onInstallTunHelper()}
                  className="eb-btn-ghost"
                >
                  修复重装
                </button>
                <button
                  type="button"
                  disabled={busy || !nativeSupported}
                  onClick={() => void onUninstallTunHelper()}
                  className="eb-btn-danger"
                >
                  卸载
                </button>
              </>
            ) : (
              <>
                <button
                  type="button"
                  disabled={busy || !nativeSupported}
                  onClick={() => void onInstallTunHelper()}
                  className="eb-btn-solid"
                >
                  开启
                </button>
                {!status.isAdmin && (
                  <button
                    type="button"
                    disabled={busy || !nativeSupported}
                    onClick={() => void onRelaunchAsAdmin()}
                    className="eb-btn-ghost"
                  >
                    以管理员重启（备用）
                  </button>
                )}
              </>
            )}
          </div>
        </div>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              关闭时后台运行
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              {isMac
                ? '关闭窗口或从 Dock 退出后保留顶部菜单栏'
                : '点右上角 × 缩小到右下角托盘，右键托盘才退出'}
            </div>
          </div>
          <input
            type="checkbox"
            disabled={isMac || !nativeSupported}
            checked={isMac || settings.minimizeToTray}
            onChange={(e) => patch({ minimizeToTray: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              开机自启并静默驻留托盘
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              系统登录后自动后台启动到托盘
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoStart}
            disabled={!nativeSupported}
            onChange={(e) => patch({ autoStart: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              启动时自动连接
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              启动软件后自动连接上次节点，无需手动开启
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoConnectOnStart}
            onChange={(e) => patch({ autoConnectOnStart: e.target.checked })}
            className="eb-switch-input"
          />
        </label>

        <label className="eb-set-row cursor-pointer">
          <div>
            <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
              启动时刷新过期远程订阅
            </div>
            <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
              启动时自动更新超过 24 小时未刷新的订阅节点与套餐余量
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoRefreshSubs}
            onChange={(e) => patch({ autoRefreshSubs: e.target.checked })}
            className="eb-switch-input"
          />
        </label>
      </section>

      {/* 5. Global Hotkeys */}
      <Hotkeys />

      {/* 6. Ports, Core Path, Data Directory & Local Backup/Restore */}
      <section className="eb-set-sec">
        <div className="eb-set-title">
          <span>端口、日志与本地备份恢复</span>
          <span className="text-[11.5px] font-normal" style={{ color: 'var(--eb-ink-muted)' }}>
            {!dataDirInfo ? '目录未知' : dataDirInfo.isCustom ? '自定义数据目录' : '默认数据目录'}
          </span>
        </div>

        {/* Ports & Core Path Inputs */}
        <div className="eb-set-row" style={{ alignItems: 'flex-start' }}>
          <div className="grid w-full grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="block text-xs font-medium" style={{ color: 'var(--eb-ink-sub)' }}>
                本地混合代理端口 (HTTP / SOCKS5)
              </label>
              <input
                type="number"
                disabled={saving}
                min={1}
                max={65535}
                value={mixed}
                onChange={(e) => setDraft({ ...draft, mixed: e.target.value })}
                className="eb-inp mt-1.5 w-full font-mono"
              />
            </div>

            <div>
              <label className="block text-xs font-medium" style={{ color: 'var(--eb-ink-sub)' }}>
                Clash API 监控端口
              </label>
              <input
                type="number"
                disabled={saving}
                min={1}
                max={65535}
                value={api}
                onChange={(e) => setDraft({ ...draft, api: e.target.value })}
                className="eb-inp mt-1.5 w-full font-mono"
              />
            </div>

            <div className="sm:col-span-2">
              <label className="flex flex-wrap items-center gap-2 text-xs font-medium" style={{ color: 'var(--eb-ink-sub)' }}>
                <span>sing-box 内核路径（可选覆盖）</span>
                <span
                  className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold"
                  style={
                    status.coreInstalled
                      ? { background: 'var(--eb-live-soft)', color: 'var(--eb-live-ink)' }
                      : { background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }
                  }
                >
                  {status.coreInstalled ? '检测到可用内核' : '未检测到内核'}
                </span>
              </label>
              <input
                type="text"
                disabled={saving}
                value={path}
                onChange={(e) => setDraft({ ...draft, path: e.target.value })}
                placeholder="内核文件完整路径，留空使用默认内核"
                className="eb-inp mt-1.5 w-full font-mono"
              />
              <p className="mt-1.5 break-all font-mono text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                {status.connected
                  ? status.viaHelper || (status.viaHelper == null && status.tunActive && !status.isAdmin)
                    ? '服务接管使用随应用提供的内核，自定义路径不适用。实际路径：' +
                      (status.activeCorePath || '未知')
                    : '运行内核：' + (status.activeCorePath || '未知')
                  : '检测路径：' + (status.corePath || '未知')}
              </p>
              {formError && (
                <p role="alert" className="mt-1 text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
                  {formError}
                </p>
              )}
              <div className="mt-2.5 flex flex-wrap items-center gap-2.5 text-xs">
                <button
                  type="button"
                  disabled={!dirty || saving || busy}
                  onClick={() => void saveNetwork()}
                  className="eb-btn-solid"
                >
                  {saving ? '正在保存…' : '应用端口与内核路径'}
                </button>
                {dirty && (
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => {
                      setDraft({})
                      setFormError('')
                    }}
                    className="eb-btn-ghost"
                  >
                    放弃更改
                  </button>
                )}
                <span style={{ color: 'var(--eb-ink-muted)' }}>
                  应用时可能重连，切换页面会放弃未应用的更改。
                </span>
              </div>
            </div>
          </div>
        </div>

        {/* Allow LAN */}
        <div className="eb-set-row" style={{ flexDirection: 'column', alignItems: 'stretch', gap: '8px' }}>
          <label className="flex cursor-pointer items-center justify-between gap-3">
            <div>
              <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
                允许局域网共享代理（Allow LAN）
              </div>
              <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
                监听 0.0.0.0，同一 Wi-Fi 下的手机、iPad 或游戏机可直接填入本机 IP 共享代理
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.allowLan}
              onChange={(e) => patch({ allowLan: e.target.checked })}
              className="eb-switch-input"
            />
          </label>

          {settings.allowLan && (
            <div
              className="flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs"
              style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border)' }}
            >
              <div style={{ color: 'var(--eb-ink-sub)' }}>
                局域网代理地址：
                <span className="eb-kbd ml-1.5">
                  {address || (!status.connected ? '未连接' : '实际地址未知，请查看诊断日志')}
                </span>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={!address}
                  onClick={() => void handleCopyLan()}
                  className="eb-btn-ghost"
                  style={{ padding: '4px 10px', fontSize: '11.5px' }}
                >
                  {copiedLan ? (
                    <>
                      <Check className="h-3 w-3" style={{ color: 'var(--eb-live)' }} />
                      已复制
                    </>
                  ) : (
                    <>
                      <Copy className="h-3 w-3" />
                      复制地址
                    </>
                  )}
                </button>
                {copyFailed && (
                  <span role="alert" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
                    复制失败，请手动选择地址
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {/* Data & Logs Directory */}
        <div className="eb-set-row" style={{ flexDirection: 'column', alignItems: 'stretch', gap: '8px' }}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0 flex-1">
              <div className="text-[13px] font-medium" style={{ color: 'var(--eb-ink)' }}>
                数据与日志存储目录
              </div>
              <div className="mt-0.5 truncate font-mono text-[11.5px]" style={{ color: 'var(--eb-ink-sub)' }}>
                {dataDirInfo?.currentDir || '目录信息暂不可用'}
              </div>
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-2">
              <button type="button" onClick={onOpenDataDir} className="eb-btn-ghost">
                <FolderOpen className="h-3.5 w-3.5" />
                打开日志目录
              </button>
              <button
                type="button"
                disabled={switchingDir || dirty || saving}
                onClick={() => void handlePickNewDir()}
                className="eb-btn-ghost"
              >
                <FolderSync className="h-3.5 w-3.5" />
                切换目录
              </button>
              {dataDirInfo?.isCustom && (
                <button
                  type="button"
                  disabled={switchingDir || dirty || saving}
                  onClick={() => prepareDirectory(dataDirInfo.defaultDir, true)}
                  className="eb-btn-ghost"
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                  恢复默认
                </button>
              )}
            </div>
          </div>

          {directoryNotice && (
            <p
              role="status"
              className="break-all rounded-lg px-3 py-2 text-xs"
              style={{ background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }}
            >
              {directoryNotice}
            </p>
          )}
          {dirError && (
            <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
              {dirError}
            </p>
          )}
          {dirty && (
            <p className="text-xs" style={{ color: 'var(--eb-warn-ink)' }}>
              切换目录前请先应用或放弃端口与内核路径更改。
            </p>
          )}
        </div>

        {/* Backup & Restore */}
        <Backup disabled={dirty || saving || switchingDir} restore={restore} />
      </section>

      {/* Data Directory Switch Confirmation Modal */}
      {pendingDir && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            className="w-full max-w-lg rounded-2xl border p-5 shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <div
                  className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl"
                  style={{ background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }}
                >
                  <AlertTriangle className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="text-sm font-bold" style={{ color: 'var(--eb-ink)' }}>
                    {pendingDir.isResetDefault ? '确认恢复默认数据目录？' : '确认切换数据存储目录？'}
                  </h3>
                  <p className="text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
                    切换将中断当前连接，切换后请核对连接状态。
                  </p>
                </div>
              </div>
              <button
                type="button"
                disabled={switchingDir}
                data-dismiss
                onClick={() => setPendingDir(null)}
                className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                style={{ color: 'var(--eb-ink-muted)' }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div
              className="mt-4 space-y-1.5 rounded-xl border p-3 text-xs"
              style={{ background: 'var(--eb-surface-2)', borderColor: 'var(--eb-border)' }}
            >
              <div>
                <span style={{ color: 'var(--eb-ink-muted)' }}>当前目录：</span>
                <span className="break-all font-mono" style={{ color: 'var(--eb-ink-sub)' }}>
                  {dataDirInfo?.currentDir}
                </span>
              </div>
              <div>
                <span style={{ color: 'var(--eb-ink)' }}>目标目录：</span>
                <span className="break-all font-mono font-semibold" style={{ color: 'var(--eb-ink)' }}>
                  {pendingDir.targetDir}
                </span>
              </div>
            </div>

            <label
              className="mt-4 flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 text-xs"
              style={{ background: 'var(--eb-surface-2)', borderColor: 'var(--eb-border)' }}
            >
              <input
                type="checkbox"
                checked={migrateData}
                disabled={switchingDir}
                onChange={(e) => {
                  setMigrateData(e.target.checked)
                  setConfirmedMigration(false)
                }}
                className="mt-0.5 h-4 w-4"
              />
              <div>
                <div className="font-medium" style={{ color: 'var(--eb-ink)' }}>
                  迁移当前节点、分组、规则与流量统计（仅用于空目录）
                </div>
                <div className="mt-0.5" style={{ color: 'var(--eb-ink-sub)' }}>
                  默认读取目标目录的已有配置，或新建空白配置。迁移前请备份目标目录，旧版程序可能覆盖已有的 state.json。
                </div>
              </div>
            </label>

            {migrateData && (
              <label className="mt-3 flex items-center gap-2 text-xs" style={{ color: 'var(--eb-warn-ink)' }}>
                <input
                  type="checkbox"
                  checked={confirmedMigration}
                  disabled={switchingDir}
                  onChange={(e) => setConfirmedMigration(e.target.checked)}
                />
                我已确认目标目录没有需要保留的配置
              </label>
            )}

            <div className="mt-5 flex items-center justify-end gap-2">
              <button
                type="button"
                disabled={switchingDir}
                data-dismiss
                onClick={() => setPendingDir(null)}
                className="eb-btn-ghost"
              >
                取消
              </button>
              <button
                type="button"
                disabled={switchingDir || (migrateData && !confirmedMigration)}
                onClick={() => void handleConfirmSwitch()}
                className="eb-btn-solid"
              >
                {switchingDir ? '正在切换...' : '确认切换目录'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
