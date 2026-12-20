import { useState } from 'react'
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
  settings: AppSettings
  status: RuntimeStatus
  dataDirInfo: DataDirInfo | null
  appVersion: string
  lanIp: string
  updateProgress: UpdateProgress
  checkingUpdate: boolean
  onUpdateSettings: (next: AppSettings) => void
  onInstallTunHelper: () => Promise<void>
  onUninstallTunHelper: () => Promise<void>
  onRelaunchAsAdmin: () => Promise<void>
  onEmergencyRecover: () => void
  onOpenDataDir: () => void
  onBrowseDataDir: () => Promise<string>
  onSwitchDataDir: (newDir: string, migrateData: boolean) => Promise<void>
  onResetDefaultDataDir: (migrateData: boolean) => Promise<void>
  onCheckForUpdate: () => Promise<void>
  onDownloadAndInstallUpdate: () => Promise<void>
  onOpenReleasePage: (url?: string) => Promise<void>
}

export function SettingsView({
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
  const [migrateData, setMigrateData] = useState(true)
  const [switchingDir, setSwitchingDir] = useState(false)
  const [copiedLan, setCopiedLan] = useState(false)
  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent)

  const handleCopyLan = async () => {
    const addr = `${lanIp}:${settings.mixedPort}`
    try {
      await navigator.clipboard.writeText(addr)
      setCopiedLan(true)
      setTimeout(() => setCopiedLan(false), 1800)
    } catch {
      // ignore clipboard errors
    }
  }

  const patch = (partial: Partial<AppSettings>) => {
    onUpdateSettings({ ...settings, ...partial })
  }

  const handlePickNewDir = async () => {
    const selected = await onBrowseDataDir()
    if (!selected || !selected.trim()) return
    setMigrateData(true)
    setPendingDir({ targetDir: selected.trim(), isResetDefault: false })
  }

  const handleConfirmSwitch = async () => {
    if (!pendingDir) return
    setSwitchingDir(true)
    try {
      if (pendingDir.isResetDefault) {
        await onResetDefaultDataDir(migrateData)
      } else {
        await onSwitchDataDir(pendingDir.targetDir, migrateData)
      }
      setPendingDir(null)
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
                直接从 GitHub Releases 检查、校验并自动替换主程序，无需手动重新下载安装包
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
              <span>{updateProgress.message || '正在更新...'}</span>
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
            <span className="min-w-0 flex-1 break-all">{updateProgress.error}</span>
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
                  {updateInfo.sha256 && (
                    <>
                      <span>·</span>
                      <span className="text-emerald-600 dark:text-emerald-400">支持 SHA-256 校验</span>
                    </>
                  )}
                </div>
              </div>

              <button
                type="button"
                disabled={isUpdatingNow || !updateInfo.downloadUrl}
                onClick={() => void onDownloadAndInstallUpdate()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-500 px-4 py-2 text-xs font-semibold text-white shadow-sm transition hover:bg-emerald-600 disabled:opacity-50 dark:text-slate-950 dark:hover:bg-emerald-400"
              >
                <Download className="h-3.5 w-3.5" />
                {isUpdatingNow ? '正在更新中...' : '立即下载并自动更新'}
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
            界面主题
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            选择适合当前环境的浅色或深色界面外观
          </span>
        </div>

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
              <h2 className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                防断网护航 & TUN 安全保护
              </h2>
              <p className="text-xs text-slate-600 dark:text-slate-400">
                彻底解决传统客户端开启 TUN 或异常崩溃后导致电脑断网的问题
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
                检测到断网或内核崩溃时立即恢复系统直连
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
                    onClick={() => void onInstallTunHelper()}
                    className="rounded-lg border border-sky-500/40 bg-sky-50 px-3 py-1.5 text-xs font-medium text-sky-700 transition hover:bg-sky-100 dark:bg-sky-500/15 dark:text-sky-200 dark:hover:bg-sky-500/25"
                  >
                    修复/重装服务
                  </button>
                  <button
                    type="button"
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
                    onClick={() => void onInstallTunHelper()}
                    className="rounded-lg bg-sky-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-sky-600 dark:text-slate-950 dark:hover:bg-sky-400"
                  >
                    一键安装服务
                  </button>
                  {!status.isAdmin && (
                    <button
                      type="button"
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
          启动、后台托盘与自动同步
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
              disabled={isMac}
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
                远程订阅每日自动刷新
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
              {dataDirInfo?.isCustom ? '自定义目录' : '默认目录'}
            </span>
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            保存节点、订阅、分流规则、流量统计与内核文件
          </span>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 dark:border-slate-800 dark:bg-slate-950">
          <div className="min-w-0 flex-1">
            <div className="truncate font-mono text-xs text-slate-800 dark:text-slate-200">
              {dataDirInfo?.currentDir || '正在读取...'}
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
              onClick={() => void handlePickNewDir()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-50 px-3 py-1.5 text-xs font-medium text-emerald-700 transition hover:bg-emerald-100 dark:bg-emerald-500/15 dark:text-emerald-300 dark:hover:bg-emerald-500/25"
            >
              <FolderSync className="h-3.5 w-3.5" />
              切换目录
            </button>
            {dataDirInfo?.isCustom && (
              <button
                type="button"
                onClick={() => {
                  setMigrateData(true)
                  setPendingDir({ targetDir: dataDirInfo.defaultDir, isResetDefault: true })
                }}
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
              value={settings.mixedPort}
              onChange={(e) => patch({ mixedPort: Number(e.target.value) || 7890 })}
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-600 dark:text-slate-400">
              Clash API 监控端口
            </label>
            <input
              type="number"
              value={settings.clashApiPort}
              onChange={(e) => patch({ clashApiPort: Number(e.target.value) || 9090 })}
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
                    {lanIp}:{settings.mixedPort}
                  </span>
                </div>
                <button
                  type="button"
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
                {status.coreInstalled ? '已内置 sing-box 内核 · 开箱即用' : '未检测到内核'}
              </span>
            </label>
            <input
              type="text"
              value={settings.corePath}
              onChange={(e) => patch({ corePath: e.target.value })}
              placeholder="默认留空即可（已内置 sing-box 1.11.4，无需手动下载）"
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950"
            />
            {status.coreInstalled && status.corePath && (
              <p className="mt-1.5 truncate font-mono text-[11px] text-slate-500">
                当前使用：{status.corePath}
              </p>
            )}
          </div>
        </div>
      </div>

      {/* Data Directory Switch Confirmation Modal */}
      {pendingDir && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80">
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
                    切换后立即生效，若代理正在运行会自动短暂重连
                  </p>
                </div>
              </div>
              <button
                onClick={() => setPendingDir(null)}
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
                onChange={(e) => setMigrateData(e.target.checked)}
                className="mt-0.5 h-4 w-4 accent-emerald-500"
              />
              <div>
                <div className="font-medium text-slate-800 dark:text-slate-200">
                  自动迁移当前所有节点、分组、分流规则与每日流量统计（推荐）
                </div>
                <div className="mt-0.5 text-slate-500 dark:text-slate-400">
                  原目录里的旧配置文件会完整保留作为安全备份，不会删除；若取消勾选，将直接读取目标目录已有配置或新建空白配置。
                </div>
              </div>
            </label>

            <div className="mt-5 flex items-center justify-end gap-2.5">
              <button
                type="button"
                disabled={switchingDir}
                onClick={() => setPendingDir(null)}
                className="rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
              >
                取消
              </button>
              <button
                type="button"
                disabled={switchingDir}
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
