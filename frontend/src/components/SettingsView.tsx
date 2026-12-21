import { Appearance, Hotkeys, Backup, type Restore } from './Preferences'
import { useState } from 'react'
import { copyText, displayError, lanAddress, networkPatch } from '../lib/safety'
import {
  AlertTriangle,
  ArrowUpCircle,
  Check,
  CheckCircle2,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  FolderSync,
  HardDrive,
  LifeBuoy,
  MonitorCog,
  Moon,
  Palette,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Sliders,
  Sun,
  Wifi,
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
  const [switchingDir, setSwitchingDir] = useState(false)
  const [copiedLan, setCopiedLan] = useState(false)
  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent)
  const nativeSupported = isMac || /win/i.test(navigator.platform) || /Windows/i.test(navigator.userAgent)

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
    <div className="space-y-6">
      {/* Software Update via GitHub Releases */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <ArrowUpCircle className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <div>
              <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                软件更新（GitHub Releases）
                <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  当前 {appVersion}
                </span>
                {updateProgress.status === 'up_to_date' && (
                  <span className="rounded bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                    已是最新版本
                  </span>
                )}
                {updateInfo?.hasUpdate && !isUpdatingNow && (
                  <span className="rounded bg-amber-50 px-2 py-0.5 text-[11px] font-semibold text-amber-700 dark:bg-amber-500/15 dark:text-amber-300">
                    发现新版本 {updateInfo.latestVersion}
                  </span>
                )}
              </div>
              <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                更新可能会中断代理并重启应用，请先保存工作。
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={checkingUpdate || isUpdatingNow}
              onClick={() => void onCheckForUpdate()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs font-medium text-slate-700 transition hover:border-emerald-500/50 hover:text-emerald-700 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:text-emerald-300"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${checkingUpdate ? 'animate-spin' : ''}`} />
              {checkingUpdate ? '正在检查...' : '检查更新'}
            </button>
            <button
              type="button"
              onClick={() => void onOpenReleasePage(updateInfo?.releaseUrl)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-600 transition hover:border-slate-300 hover:text-slate-900 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:hover:text-slate-100"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              GitHub 发布页
            </button>
          </div>
        </div>

        {/* Auto-check toggle */}
        <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 dark:border-slate-800 dark:bg-slate-950/60">
          <div>
            <div className="text-xs font-medium text-slate-800 dark:text-slate-200">
              启动时自动检查更新
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">
              开启代理后自动通过代理加速访问 GitHub，无代理时自动回退直连
            </div>
          </div>
          <input
            type="checkbox"
            checked={settings.autoCheckUpdate}
            onChange={(e) => patch({ autoCheckUpdate: e.target.checked })}
            className="h-4 w-4 shrink-0 accent-emerald-500"
          />
        </label>

        {/* Active Download / Verify / Install Progress Bar */}
        {isUpdatingNow && (
          <div className="space-y-2 rounded-xl border border-emerald-500/35 bg-emerald-50/60 p-3.5 dark:border-emerald-500/30 dark:bg-emerald-500/10">
            <div className="flex items-center justify-between text-xs font-medium text-emerald-800 dark:text-emerald-200">
              <span>{!updateInfo?.sha256 && updateProgress.status === 'verifying'
                ? '正在检查更新包，未提供 SHA-256 摘要'
                : !updateInfo?.sha256 && updateProgress.status === 'installing'
                  ? '正在安装，未核对 SHA-256 摘要'
                  : updateProgress.message || '正在更新…'}</span>
              <span className="font-mono">
                {updateProgress.totalBytes > 0
                  ? `${formatBytes(updateProgress.downloadedBytes)} / ${formatBytes(updateProgress.totalBytes)} (${Math.round(updateProgress.percent)}%)`
                  : `${Math.round(updateProgress.percent)}%`}
              </span>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-emerald-200/80 dark:bg-slate-800">
              <div
                className="h-full rounded-full bg-emerald-500 transition-all duration-200"
                style={{ width: `${Math.max(4, Math.min(100, updateProgress.percent || 4))}%` }}
              />
            </div>
          </div>
        )}

        {/* Update Error Banner */}
        {updateProgress.status === 'error' && updateProgress.error && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700 dark:border-rose-500/35 dark:bg-rose-500/10 dark:text-rose-200">
            <span>{displayError(updateProgress.error)}。请确认代理是否仍在运行。</span>
            <button
              type="button"
              onClick={() => void onOpenReleasePage(updateInfo?.releaseUrl)}
              className="shrink-0 rounded-lg border border-rose-300 bg-white px-2.5 py-1 text-[11px] font-medium text-rose-700 hover:bg-rose-100 dark:border-rose-500/40 dark:bg-slate-900 dark:text-rose-200"
            >
              前往浏览器手动下载
            </button>
          </div>
        )}

        {/* Available Release Details + One-Click Update Action */}
        {updateInfo?.hasUpdate && (
          <div className="space-y-3 rounded-xl border border-emerald-200 bg-emerald-50/40 p-4 dark:border-emerald-500/30 dark:bg-emerald-500/5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                  {updateInfo.releaseName || `ElevenBox ${updateInfo.latestVersion}`}
                </div>
                <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400">
                  <span className="font-mono">{updateInfo.latestVersion}</span>
                  {updateInfo.assetName && (
                    <>
                      <span>·</span>
                      <span className="font-mono">{updateInfo.assetName}</span>
                    </>
                  )}
                  {updateInfo.assetSize > 0 && (
                    <>
                      <span>·</span>
                      <span>{formatBytes(updateInfo.assetSize)}</span>
                    </>
                  )}
                  {updateInfo.publishedAt && (
                    <>
                      <span>·</span>
                      <span>{updateInfo.publishedAt.slice(0, 10)}</span>
                    </>
                  )}
                  {updateInfo.sha256 ? (
                    <span className="text-emerald-600">提供 SHA-256 摘要</span>
                  ) : (
                    <span className="text-amber-600">未提供 SHA-256 摘要，建议前往发布页核实</span>
                  )}
                </div>
              </div>

              <button
                type="button"
                disabled={checkingUpdate || isUpdatingNow || !updateInfo.downloadUrl}
                onClick={() => {
                  if (updateInfo.sha256 || window.confirm('未提供 SHA-256 摘要，无法核对下载文件的摘要。仍要继续更新吗？')) {
                    void onDownloadAndInstallUpdate()
                  }
                }}
                className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-white shadow-sm transition hover:bg-emerald-600 disabled:opacity-50 dark:text-slate-950 dark:hover:bg-emerald-400"
              >
                <Download className="h-3.5 w-3.5" />
                {isUpdatingNow ? '正在更新中...' : updateInfo.downloadUrl ? '立即下载并自动更新' : '无自动安装包，请访问发布页'}
              </button>
            </div>

            {updateInfo.releaseNotes && (
              <pre className="max-h-40 overflow-y-auto whitespace-pre-wrap rounded-lg border border-slate-200/80 bg-white/90 p-3 font-sans text-xs leading-relaxed text-slate-700 dark:border-slate-800 dark:bg-slate-950/70 dark:text-slate-300">
                {updateInfo.releaseNotes}
              </pre>
            )}
          </div>
        )}
      </div>

      {/* Appearance Theme Switcher (Day white default / Night dark optional) */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Palette className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            外观 · 界面主题
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            选择适合当前环境的浅色或深色界面外观
          </span>
        </div>

        <Appearance settings={settings} patch={patch} />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {/* Day / Light White Theme Card (Default) */}
          <button
            type="button"
            onClick={() => patch({ theme: 'light' })}
            className={`flex items-center justify-between rounded-2xl border p-4 text-left transition ${
              currentTheme === 'light'
                ? 'border-emerald-500/70 bg-emerald-50/70 shadow-xs dark:bg-emerald-500/10'
                : 'border-slate-200 bg-slate-50/70 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-950/60 dark:hover:border-slate-700'
            }`}
          >
            <div className="flex items-center gap-3.5">
              {/* Miniature Light UI Preview */}
              <div
                aria-hidden="true"
                className="flex h-11 w-14 shrink-0 gap-1 overflow-hidden rounded-xl border border-slate-200 bg-slate-100 p-1 shadow-xs"
              >
                <div className="flex w-3.5 flex-col gap-1 rounded-md border border-slate-200/80 bg-white p-0.5">
                  <span className="h-1.5 w-full rounded-xs bg-emerald-500" />
                  <span className="h-1 w-full rounded-xs bg-slate-200" />
                  <span className="h-1 w-2/3 rounded-xs bg-slate-200" />
                </div>
                <div className="flex flex-1 flex-col gap-1">
                  <div className="flex items-center justify-between rounded-md border border-slate-200/80 bg-white px-1 py-0.5">
                    <span className="h-1 w-3 rounded-full bg-slate-300" />
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  </div>
                  <div className="flex-1 rounded-md border border-slate-200/80 bg-white p-1">
                    <span className="block h-1 w-3/4 rounded-full bg-slate-200" />
                    <span className="mt-1 block h-1 w-1/2 rounded-full bg-emerald-200" />
                  </div>
                </div>
              </div>

              <div>
                <div className="flex items-center gap-1.5 text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <Sun className="h-3.5 w-3.5 text-amber-500" />
                  白天模式
                  <span className="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300">
                    默认
                  </span>
                </div>
                <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  纯净白玉亮色界面，适合日间办公与阅读
                </div>
              </div>
            </div>
            {currentTheme === 'light' && (
              <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-500 dark:text-emerald-400" />
            )}
          </button>

          {/* Night / Dark Theme Card */}
          <button
            type="button"
            onClick={() => patch({ theme: 'dark' })}
            className={`flex items-center justify-between rounded-2xl border p-4 text-left transition ${
              currentTheme === 'dark'
                ? 'border-emerald-500/70 bg-emerald-50/70 shadow-xs dark:bg-emerald-500/10'
                : 'border-slate-200 bg-slate-50/70 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-950/60 dark:hover:border-slate-700'
            }`}
          >
            <div className="flex items-center gap-3.5">
              {/* Miniature Dark UI Preview */}
              <div
                aria-hidden="true"
                className="flex h-11 w-14 shrink-0 gap-1 overflow-hidden rounded-xl border border-slate-700 bg-slate-950 p-1 shadow-xs"
              >
                <div className="flex w-3.5 flex-col gap-1 rounded-md border border-slate-800 bg-slate-900 p-0.5">
                  <span className="h-1.5 w-full rounded-xs bg-emerald-400" />
                  <span className="h-1 w-full rounded-xs bg-slate-700" />
                  <span className="h-1 w-2/3 rounded-xs bg-slate-700" />
                </div>
                <div className="flex flex-1 flex-col gap-1">
                  <div className="flex items-center justify-between rounded-md border border-slate-800 bg-slate-900 px-1 py-0.5">
                    <span className="h-1 w-3 rounded-full bg-slate-600" />
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                  </div>
                  <div className="flex-1 rounded-md border border-slate-800 bg-slate-900 p-1">
                    <span className="block h-1 w-3/4 rounded-full bg-slate-700" />
                    <span className="mt-1 block h-1 w-1/2 rounded-full bg-emerald-500/60" />
                  </div>
                </div>
              </div>

              <div>
                <div className="flex items-center gap-1.5 text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <Moon className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
                  夜晚模式
                  <span className="rounded bg-slate-200/80 px-1.5 py-0.5 text-[10px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                    暗夜极客
                  </span>
                </div>
                <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  深邃暗夜低眩光界面，夜间使用更护眼
                </div>
              </div>
            </div>
            {currentTheme === 'dark' && (
              <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-500 dark:text-emerald-400" />
            )}
          </button>
        </div>
      </div>

      {/* Anti-disconnect Guard & Emergency Recovery */}
      <div className="space-y-4 rounded-2xl border border-emerald-200 bg-emerald-50/50 p-5 dark:border-emerald-500/30 dark:bg-emerald-500/5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <ShieldCheck className="h-5 w-5 text-emerald-600 dark:text-emerald-400" />
            <div>
              <h2 className="text-sm font-semibold leading-6 text-slate-900 dark:text-slate-100">
                防断网护航 & TUN 安全保护
              </h2>
              <p className="text-xs text-slate-600 dark:text-slate-400">
              配置连接自检与失败回滚。网络异常时可尝试手动急救。
              </p>
            </div>
          </div>

          <button
            onClick={onEmergencyRecover}
            className="inline-flex items-center gap-1.5 rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-600 dark:hover:bg-rose-400"
          >
            <LifeBuoy className="h-4 w-4" />
            一键网络急救
          </button>
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                启动后连通性健康自检
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400">
                开启代理或 TUN 后自动探测网络是否真正畅通
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoHealthCheck}
              onChange={(e) => patch({ autoHealthCheck: e.target.checked })}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                自检失败自动回滚网络
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400">
                连接自检失败时停止内核并尝试恢复网络配置
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoRollback}
              onChange={(e) => patch({ autoRollback: e.target.checked })}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                TUN 协议栈模式
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400">
                {isMac ? '推荐 gvisor 或 mixed，macOS 下稳定低占用' : '推荐 gvisor，Windows 下兼容性最稳定'}
              </div>
            </div>
            <select
              value={settings.tunStack}
              onChange={(e) => patch({ tunStack: e.target.value as AppSettings['tunStack'] })}
              className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs text-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
            >
              <option value="gvisor">gvisor（推荐防断网）</option>
              <option value="mixed">mixed（均衡）</option>
              <option value="system">system（高性能）</option>
            </select>
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                自动优选最快节点
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400">
                一键开启且未指定节点时自动测速选优
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoSelectBest}
              onChange={(e) => patch({ autoSelectBest: e.target.checked })}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none md:col-span-2">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                节点掉线自动故障转移（Auto-Failover）
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400">
                后台每 45 秒轻量保活探测，连续 2 次不可达时自动切换至同组或全局最快备用节点
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoFailover}
              onChange={(e) => patch({ autoFailover: e.target.checked })}
              className="h-4 w-4 shrink-0 accent-emerald-500"
            />
          </label>

          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs dark:border-slate-800 dark:bg-slate-900/80 dark:shadow-none md:col-span-2">
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2 text-sm font-medium text-slate-900 dark:text-slate-100">
                <span>TUN 后台护航服务（免管理员重启）</span>
                <span
                  className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                    status.helperRunning
                      ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                      : status.helperInstalled
                        ? 'bg-amber-50 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
                        : 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300'
                  }`}
                >
                  {status.helperRunning ? '运行中 · 免提权' : status.helperInstalled ? '需启动或更新' : '未安装'}
                </span>
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                {isMac
                  ? '使用 macOS LaunchDaemon 和随应用提供的内核。安装或升级服务时需要授权。'
                  : '使用 Windows 服务和内置内核。安装或升级服务时需要授权。'}
              </div>
            </div>
            <div className="flex shrink-0 flex-wrap items-center gap-2">
              {status.helperRunning || status.helperInstalled ? (
                <>
                  <button
                    type="button"
                    disabled={busy || !nativeSupported}
                    onClick={() => void onInstallTunHelper()}
                    className="rounded-lg border border-sky-500/40 bg-sky-50 px-3 py-1.5 text-xs font-medium text-sky-700 transition hover:bg-sky-100 dark:bg-sky-500/15 dark:text-sky-200 dark:hover:bg-sky-500/25"
                  >
                    修复/重装服务
                  </button>
                  <button
                    type="button"
                    disabled={busy || !nativeSupported}
                    onClick={() => void onUninstallTunHelper()}
                    className="rounded-lg border border-rose-500/35 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100 dark:bg-rose-500/10 dark:text-rose-300 dark:hover:bg-rose-500/20"
                  >
                    卸载服务
                  </button>
                </>
              ) : (
                <>
                  <button
                    type="button"
                    disabled={busy || !nativeSupported}
                    onClick={() => void onInstallTunHelper()}
                    className="rounded-lg bg-sky-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-sky-600 dark:text-slate-950 dark:hover:bg-sky-400"
                  >
                    一键安装服务
                  </button>
                  {!status.isAdmin && (
                    <button
                      type="button"
                      disabled={busy || !nativeSupported}
                      onClick={() => void onRelaunchAsAdmin()}
                      className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300"
                    >
                      以管理员重启（备用）
                    </button>
                  )}
                </>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Startup & System Tray Behavior */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
          <MonitorCog className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            启动、后台托盘与自动同步{!nativeSupported && '（当前平台不支持托盘、自启与 TUN 服务）'}
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                关闭时后台运行
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                {isMac
                  ? '关闭窗口或从 Dock 退出后保留菜单栏。单击菜单栏图标开关代理，右键或按住 Control 单击可显示窗口或彻底退出。'
                  : '点右上角 × 缩小到右下角托盘，右键托盘才退出'}
              </div>
            </div>
            <input
              type="checkbox"
              disabled={isMac || !nativeSupported}
              checked={isMac || settings.minimizeToTray}
              onChange={(e) => patch({ minimizeToTray: e.target.checked })}
              className="h-4 w-4 shrink-0 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                开机自动启动
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                {isMac
                  ? '开机登录后自动静默启动到顶部菜单栏'
                  : '电脑重启后自动静默启动到右下角托盘'}
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoStart}
              disabled={!nativeSupported}
              onChange={(e) => patch({ autoStart: e.target.checked })}
              className="h-4 w-4 shrink-0 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                启动时自动连接
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                启动软件后自动连接上次节点，无需手动开启
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoConnectOnStart}
              onChange={(e) => patch({ autoConnectOnStart: e.target.checked })}
              className="h-4 w-4 shrink-0 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                启动时刷新过期远程订阅
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                启动时自动更新超过 24 小时未刷新的订阅节点与套餐余量
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoRefreshSubs}
              onChange={(e) => patch({ autoRefreshSubs: e.target.checked })}
              className="h-4 w-4 shrink-0 accent-emerald-500"
            />
          </label>
        </div>
      </div>

      <Hotkeys />
      <Backup disabled={dirty || saving || switchingDir} restore={restore} />
      {/* Data Directory Viewer & Switcher */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <HardDrive className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            数据存储目录
            <span
              className={`rounded px-1.5 py-0.5 text-[11px] font-medium ${
                dataDirInfo?.isCustom
                  ? 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
                  : 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300'
              }`}
            >
              {!dataDirInfo ? '未知' : dataDirInfo.isCustom ? '自定义目录' : '默认目录'}
            </span>
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            保存节点、订阅、分流规则、流量统计与内核文件
          </span>
        </div>
        {directoryNotice && <p role="status" className="break-all rounded-lg bg-amber-100 p-3 text-xs text-amber-900">{directoryNotice}</p>}
        {dirError && <p role="alert" className="text-xs text-rose-600">{dirError}</p>}
        {dirty && <p className="text-xs text-amber-600">切换目录前请先应用或放弃端口与内核路径更改。</p>}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 dark:border-slate-800 dark:bg-slate-950">
          <div className="min-w-0 flex-1">
            <div className="truncate font-mono text-xs text-slate-800 dark:text-slate-200">
                {dataDirInfo?.currentDir || '目录信息暂不可用'}
            </div>
            {dataDirInfo?.stateFilePath && (
              <div className="mt-0.5 truncate font-mono text-[11px] text-slate-400 dark:text-slate-500">
                配置文件：{dataDirInfo.stateFilePath}
              </div>
            )}
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={onOpenDataDir}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 transition hover:border-slate-300 hover:text-slate-900 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:border-slate-600"
            >
              <FolderOpen className="h-3.5 w-3.5" />
              打开目录
            </button>
            <button
              type="button"
              disabled={switchingDir || dirty || saving}
              onClick={() => void handlePickNewDir()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-50 px-3 py-1.5 text-xs font-medium text-emerald-700 transition hover:bg-emerald-100 dark:bg-emerald-500/15 dark:text-emerald-300 dark:hover:bg-emerald-500/25"
            >
              <FolderSync className="h-3.5 w-3.5" />
              切换目录
            </button>
            {dataDirInfo?.isCustom && (
              <button
                type="button"
                disabled={switchingDir || dirty || saving}
                onClick={() => prepareDirectory(dataDirInfo.defaultDir, true)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:border-amber-400/60 hover:text-amber-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300 dark:hover:text-amber-300"
              >
                <RotateCcw className="h-3.5 w-3.5" />
                恢复默认
              </button>
            )}
          </div>
        </div>
      </div>

      {/* Ports & Core */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
          <Sliders className="h-4 w-4 text-sky-600 dark:text-sky-400" />
          端口与内核配置
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-slate-600 dark:text-slate-400">
              本地混合代理端口 (HTTP / SOCKS5)
            </label>
            <input
              type="number"
              disabled={saving}
              min={1} max={65535}
              value={mixed}
              onChange={(e) => setDraft({ ...draft, mixed: e.target.value })}
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-600 dark:text-slate-400">
              Clash API 监控端口
            </label>
            <input
              type="number"
              disabled={saving}
              min={1} max={65535}
              value={api}
              onChange={(e) => setDraft({ ...draft, api: e.target.value })}
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950"
            />
          </div>

          <div className="md:col-span-2 space-y-2.5">
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
              <div className="flex items-center gap-2.5">
                <Wifi className="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
                <div>
                  <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                    允许局域网共享代理（Allow LAN）
                  </div>
                  <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                    监听 0.0.0.0，同一 Wi-Fi 下的手机、iPad、Switch / PS5 可直接填写本机 IP 与端口共享代理
                  </div>
                </div>
              </div>
              <input
                type="checkbox"
                checked={settings.allowLan}
                onChange={(e) => patch({ allowLan: e.target.checked })}
                className="h-4 w-4 shrink-0 accent-emerald-500"
              />
            </label>

            {settings.allowLan && (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-200 bg-emerald-50/60 px-3.5 py-2.5 text-xs dark:border-emerald-500/30 dark:bg-emerald-500/10">
                <div className="text-emerald-800 dark:text-emerald-200">
                  局域网 HTTP / SOCKS5 代理地址：
                  <span className="ml-1.5 rounded bg-white/90 px-2 py-0.5 font-mono font-semibold text-slate-900 dark:bg-slate-950/80 dark:text-emerald-300">
                    {address || (!status.connected ? '未连接' : '实际地址未知，请查看诊断日志')}
                  </span>
                </div>
                <button
                  type="button"
                  disabled={!address}
                  onClick={() => void handleCopyLan()}
                  className="inline-flex items-center gap-1 rounded-lg border border-emerald-300 bg-white px-2.5 py-1 text-[11px] font-medium text-emerald-700 transition hover:bg-emerald-100 dark:border-emerald-500/40 dark:bg-slate-900 dark:text-emerald-300"
                >
                  {copiedLan ? (
                    <>
                      <Check className="h-3 w-3" />
                      已复制
                    </>
                  ) : (
                    <>
                      <Copy className="h-3 w-3" />
                      复制地址
                    </>
                  )}
                </button>
                {copyFailed && <span role="alert">复制失败，请手动选择地址</span>}
              </div>
            )}
          </div>

          <div className="md:col-span-2">
            <label className="block text-xs font-medium text-slate-600 dark:text-slate-400">
              sing-box 内核路径（可选覆盖）
              <span
                className={`ml-2 rounded px-1.5 py-0.5 text-[11px] ${
                  status.coreInstalled
                    ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                    : 'bg-amber-50 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
                }`}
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
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950"
            />
            <p className="mt-1.5 break-all font-mono text-[11px] text-slate-500">
              {status.connected
                ? status.viaHelper || (status.viaHelper == null && status.tunActive && !status.isAdmin)
                  ? '服务接管使用随应用提供的内核，自定义路径不适用。实际路径：' + (status.activeCorePath || '未知')
                  : '运行内核：' + (status.activeCorePath || '未知')
                : '检测路径：' + (status.corePath || '未知')}
            </p>
            {formError && <p role="alert" className="text-xs text-rose-600">{formError}</p>}
            <div className="mt-3 flex items-center gap-3 text-xs">
              <button disabled={!dirty || saving || busy} onClick={() => void saveNetwork()}
                className="rounded-lg bg-emerald-600 px-3 py-2 text-white disabled:opacity-50">
                {saving ? '正在保存…' : '应用端口与内核路径'}
              </button>
              {dirty && <button disabled={saving} onClick={() => { setDraft({}); setFormError('') }}>放弃更改</button>}
              <span>应用时可能重连，切换页面会放弃未应用的更改。</span>
            </div>
          </div>
        </div>
      </div>

      {/* Data Directory Switch Confirmation Modal */}
      {pendingDir && (
        <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80">
          <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white p-5 shadow-2xl dark:border-slate-800 dark:bg-slate-900">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-amber-50 text-amber-600 dark:bg-amber-500/15 dark:text-amber-400">
                  <AlertTriangle className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                    {pendingDir.isResetDefault ? '确认恢复默认数据目录？' : '确认切换数据存储目录？'}
                  </h3>
                  <p className="text-xs text-slate-500 dark:text-slate-400">
                    切换将中断当前连接，切换后请核对连接状态。
                  </p>
                </div>
              </div>
              <button
                disabled={switchingDir}
                data-dismiss onClick={() => setPendingDir(null)}
                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs dark:border-slate-800 dark:bg-slate-950">
              <div>
                <span className="text-slate-500">当前目录：</span>
                <span className="break-all font-mono text-slate-700 dark:text-slate-300">
                  {dataDirInfo?.currentDir}
                </span>
              </div>
              <div>
                <span className="text-emerald-600 dark:text-emerald-400">目标目录：</span>
                <span className="break-all font-mono font-medium text-slate-900 dark:text-slate-100">
                  {pendingDir.targetDir}
                </span>
              </div>
            </div>

            <label className="mt-4 flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-200 bg-slate-50/70 p-3 text-xs dark:border-slate-800 dark:bg-slate-950/60">
              <input
                type="checkbox"
                checked={migrateData}
                disabled={switchingDir}
                onChange={(e) => { setMigrateData(e.target.checked); setConfirmedMigration(false) }}
                className="mt-0.5 h-4 w-4 accent-emerald-500"
              />
              <div>
                <div className="font-medium text-slate-800 dark:text-slate-200">
                  迁移当前节点、分组、规则与流量统计（仅用于空目录）
                </div>
                <div className="mt-0.5 text-slate-500 dark:text-slate-400">
                  默认读取目标目录的已有配置，或新建空白配置。迁移前请备份目标目录，旧版程序可能覆盖已有的 state.json。
                </div>
              </div>
            </label>
            {migrateData && (
              <label className="mt-3 flex items-center gap-2 text-xs text-amber-700 dark:text-amber-300">
                <input type="checkbox" checked={confirmedMigration} disabled={switchingDir}
                  onChange={e => setConfirmedMigration(e.target.checked)} />
                我已确认目标目录没有需要保留的配置
              </label>
            )}
            <div className="mt-5 flex items-center justify-end gap-2.5">
              <button
                type="button"
                disabled={switchingDir}
                data-dismiss onClick={() => setPendingDir(null)}
                className="rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
              >
                取消
              </button>
              <button
                type="button"
                disabled={switchingDir || (migrateData && !confirmedMigration)}
                onClick={() => void handleConfirmSwitch()}
                className="rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-emerald-600 disabled:opacity-50 dark:text-slate-950 dark:hover:bg-emerald-400"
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
