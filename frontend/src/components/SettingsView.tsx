import {
  CheckCircle2,
  LifeBuoy,
  MonitorCog,
  Moon,
  Palette,
  ShieldCheck,
  Sliders,
  Sun,
} from 'lucide-react'
import type { AppSettings, RuntimeStatus } from '../types'

interface Props {
  settings: AppSettings
  status: RuntimeStatus
  onUpdateSettings: (next: AppSettings) => void
  onEmergencyRecover: () => void
}

export function SettingsView({ settings, status, onUpdateSettings, onEmergencyRecover }: Props) {
  const patch = (partial: Partial<AppSettings>) => {
    onUpdateSettings({ ...settings, ...partial })
  }

  const currentTheme = settings.theme === 'light' ? 'light' : 'dark'

  return (
    <div className="space-y-6">
      {/* Appearance Theme Switcher (Night default / Day white style) */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
            <Palette className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
            界面主题与品牌图标
          </div>
          <span className="text-xs text-slate-500 dark:text-slate-400">
            切换后自动同步界面配色、专属 Logo 与窗口标题栏
          </span>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
              <img
                src="/logo.png"
                alt="夜晚主题 Logo"
                className="h-11 w-11 rounded-xl border border-slate-800 shadow-sm"
              />
              <div>
                <div className="flex items-center gap-1.5 text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <Moon className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
                  夜晚模式
                  <span className="rounded bg-slate-200/80 px-1.5 py-0.5 text-[10px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                    默认
                  </span>
                </div>
                <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  深邃暗夜极客风格 + 曜石黑荧光 Logo
                </div>
              </div>
            </div>
            {currentTheme === 'dark' && (
              <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-500 dark:text-emerald-400" />
            )}
          </button>

          {/* Day / Light White Theme Card */}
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
              <img
                src="/logo-light.png"
                alt="白天主题 Logo"
                className="h-11 w-11 rounded-xl border border-slate-200 shadow-sm"
              />
              <div>
                <div className="flex items-center gap-1.5 text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <Sun className="h-3.5 w-3.5 text-amber-500" />
                  白天模式
                  <span className="rounded bg-sky-100 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-500/20 dark:text-sky-300">
                    白色极简
                  </span>
                </div>
                <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                  纯净白玉亮色风格 + 冰晶浅色 Logo
                </div>
              </div>
            </div>
            {currentTheme === 'light' && (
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
                推荐 gvisor，Windows 下兼容性最稳定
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
        </div>
      </div>

      {/* Startup & System Tray Behavior */}
      <div className="space-y-4 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
        <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
          <MonitorCog className="h-4 w-4 text-emerald-600 dark:text-emerald-400" />
          启动与后台托盘
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 dark:border-slate-800 dark:bg-slate-950/60">
            <div>
              <div className="text-sm font-medium text-slate-900 dark:text-slate-100">
                关闭时后台运行
              </div>
              <div className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                点右上角 × 缩小到右下角托盘，右键托盘才退出
              </div>
            </div>
            <input
              type="checkbox"
              checked={settings.minimizeToTray}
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
                电脑重启后自动静默启动到右下角托盘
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
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100"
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
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100"
            />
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
              className="mt-1.5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 font-mono text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500"
            />
            {status.coreInstalled && status.corePath && (
              <p className="mt-1.5 truncate font-mono text-[11px] text-slate-500">
                当前使用：{status.corePath}
              </p>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}
