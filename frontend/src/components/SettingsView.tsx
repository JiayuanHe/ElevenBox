import { LifeBuoy, MonitorCog, ShieldCheck, Sliders } from 'lucide-react'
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

  return (
    <div className="space-y-6">
      {/* Anti-disconnect Guard & Emergency Recovery */}
      <div className="rounded-2xl border border-emerald-500/30 bg-emerald-500/5 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <ShieldCheck className="h-5 w-5 text-emerald-400" />
            <div>
              <h2 className="text-sm font-semibold text-slate-100">防断网护航 & TUN 安全保护</h2>
              <p className="text-xs text-slate-400">
                彻底解决传统客户端开启 TUN 或异常崩溃后导致电脑断网的问题
              </p>
            </div>
          </div>

          <button
            onClick={onEmergencyRecover}
            className="inline-flex items-center gap-1.5 rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
          >
            <LifeBuoy className="h-4 w-4" />
            一键网络急救
          </button>
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-800 bg-slate-900/80 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">启动后连通性健康自检</div>
              <div className="text-xs text-slate-400">开启代理或 TUN 后自动探测网络是否真正畅通</div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoHealthCheck}
              onChange={(e) => patch({ autoHealthCheck: e.target.checked })}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-800 bg-slate-900/80 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">自检失败自动回滚网络</div>
              <div className="text-xs text-slate-400">检测到断网或内核崩溃时立即恢复系统直连</div>
            </div>
            <input
              type="checkbox"
              checked={settings.autoRollback}
              onChange={(e) => patch({ autoRollback: e.target.checked })}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-800 bg-slate-900/80 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">TUN 协议栈模式</div>
              <div className="text-xs text-slate-400">推荐 gvisor，Windows 下兼容性最稳定</div>
            </div>
            <select
              value={settings.tunStack}
              onChange={(e) => patch({ tunStack: e.target.value as AppSettings['tunStack'] })}
              className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-100"
            >
              <option value="gvisor">gvisor（推荐防断网）</option>
              <option value="mixed">mixed（均衡）</option>
              <option value="system">system（高性能）</option>
            </select>
          </label>

          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-800 bg-slate-900/80 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">自动优选最快节点</div>
              <div className="text-xs text-slate-400">一键开启且未指定节点时自动测速选优</div>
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
      <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-5 space-y-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
          <MonitorCog className="h-4 w-4 text-emerald-400" />
          启动与后台托盘
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">关闭时后台运行</div>
              <div className="mt-0.5 text-xs text-slate-400">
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

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">开机自动启动</div>
              <div className="mt-0.5 text-xs text-slate-400">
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

          <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div>
              <div className="text-sm font-medium text-slate-100">启动时自动连接</div>
              <div className="mt-0.5 text-xs text-slate-400">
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
      <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-5 space-y-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
          <Sliders className="h-4 w-4 text-sky-400" />
          端口与内核配置
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-slate-400">本地混合代理端口 (HTTP / SOCKS5)</label>
            <input
              type="number"
              value={settings.mixedPort}
              onChange={(e) => patch({ mixedPort: Number(e.target.value) || 7890 })}
              className="mt-1.5 w-full rounded-xl border border-slate-800 bg-slate-950 px-3.5 py-2 text-sm font-mono text-slate-100 focus:border-emerald-500/60 focus:outline-none"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400">Clash API 监控端口</label>
            <input
              type="number"
              value={settings.clashApiPort}
              onChange={(e) => patch({ clashApiPort: Number(e.target.value) || 9090 })}
              className="mt-1.5 w-full rounded-xl border border-slate-800 bg-slate-950 px-3.5 py-2 text-sm font-mono text-slate-100 focus:border-emerald-500/60 focus:outline-none"
            />
          </div>

          <div className="md:col-span-2">
            <label className="block text-xs font-medium text-slate-400">
              sing-box 内核路径（可选覆盖）
              <span
                className={`ml-2 rounded px-1.5 py-0.5 text-[11px] ${
                  status.coreInstalled
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-amber-500/15 text-amber-300'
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
              className="mt-1.5 w-full rounded-xl border border-slate-800 bg-slate-950 px-3.5 py-2 text-sm font-mono text-slate-100 placeholder:text-slate-500 focus:border-emerald-500/60 focus:outline-none"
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
