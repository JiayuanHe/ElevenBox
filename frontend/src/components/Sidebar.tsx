import { useLayoutEffect, useState } from 'react'
import { Activity, Eye, EyeOff, Gauge, Globe, Moon, PanelLeftClose, Settings, Split, Sun } from 'lucide-react'
import type { RuntimeStatus } from '../types'
import './sidebar.css'

export const NAV_ITEMS = [
  { id: 'dashboard', label: '一键总览', short: '总览', icon: Gauge },
  { id: 'nodes', label: '节点与订阅', short: '节点', icon: Globe },
  { id: 'routing', label: '可视化分流', short: '分流', icon: Split },
  { id: 'monitor', label: '实时诊断', short: '诊断', icon: Activity },
  { id: 'settings', label: '安全与设置', short: '设置', icon: Settings },
] as const
export type NavTab = typeof NAV_ITEMS[number]['id']

function useLocalFlag(key: string) {
  const [value, setValue] = useState(() => {
    try { return localStorage.getItem(key) === 'true' }
    catch { return false }
  })
  return [value, () => {
    setValue(!value)
    try { localStorage.setItem(key, String(!value)) }
    catch { /* Storage may be disabled. Keep the in-memory preference. */ }
  }] as const
}

function connection(status: RuntimeStatus, statusError: string) {
  if (statusError === '正在读取运行状态') return { kind: 'idle', label: '读取中', tag: '' }
  if (statusError || status.lastError || status.systemProxyError || status.tunError ||
      status.healthStatus === 'degraded' || status.healthStatus === 'rolled_back' ||
      status.configWarnings?.some(w => w.level === 'error')) {
    return { kind: 'error', label: '连接异常', tag: '去排查' }
  }
  if (status.connecting) return { kind: 'idle', label: '连接中', tag: '' }
  return status.connected
    ? { kind: 'connected', label: '已连接', tag: '保护中' }
    : { kind: 'idle', label: '未连接', tag: '待机' }
}

interface SidebarProps {
  tab: NavTab
  navigate: (next: NavTab) => void
  status: RuntimeStatus
  statusError: string
  hasUpdate: boolean
  light: boolean
  onTheme: (theme: 'light' | 'dark') => void
}

export function Sidebar({ tab, navigate, status, statusError, hasUpdate, light, onTheme }: SidebarProps) {
  const [compact, toggleCompact] = useLocalFlag('elevenbox.sidebar.collapsed')
  const [hidden, toggleHidden] = useLocalFlag('elevenbox.sidebar.hideNormal')
  const [narrow, setNarrow] = useState(() => window.innerWidth < 760)
  useLayoutEffect(() => {
    const resize = () => setNarrow(window.innerWidth < 760)
    window.addEventListener('resize', resize)
    return () => window.removeEventListener('resize', resize)
  }, [])
  const collapsed = narrow || compact
  const foldLabel = narrow ? '窗口较窄，导航栏已自动收起' : collapsed ? '展开导航栏' : '收起导航栏'
  const { kind, label, tag } = connection(status, statusError)
  const problem = kind === 'error'
  const statusTitle = [label, tag].filter(Boolean).join(' · ')
  const indicator = <>
    <span className="eb-dot" />
    {!collapsed && <><span>{label}</span><span>{tag}</span></>}
  </>
  const themeLabel = light ? '切换到深色' : '切换到浅色'

  return (
    <aside className="eb-sidebar" data-collapsed={collapsed} aria-label="侧栏">
      <header>
        <img src={light ? '/logo-light.png' : '/logo.png'} alt="ElevenBox" width={28} height={28} />
        {!collapsed && <span>ElevenBox</span>}
        <button type="button" title={foldLabel} aria-label={foldLabel} aria-expanded={!collapsed}
          aria-controls="eb-nav" disabled={narrow} onClick={toggleCompact}>
          <PanelLeftClose size={16} />
        </button>
      </header>
      <nav id="eb-nav" aria-label="主导航">
        {NAV_ITEMS.map(({ id, label, short, icon: Icon }) => {
          const title = id === 'settings' && hasUpdate ? '安全与设置 · 有可用更新' : label
          return (
            <button key={id} type="button" title={title} aria-label={title}
              aria-current={tab === id ? 'page' : undefined} onClick={() => navigate(id)}>
              <Icon size={17} strokeWidth={1.8} />
              <span>{collapsed ? short : label}</span>
              {id === 'settings' && hasUpdate && <i className="eb-update-dot" />}
            </button>
          )
        })}
      </nav>
      <footer>
        {tab === 'settings' && (
          <button type="button" role="switch" aria-checked={!hidden} className="eb-status-switch"
            title="显示正常连接状态，异常始终显示" aria-label="显示正常连接状态" onClick={toggleHidden}>
            {hidden ? <EyeOff size={15} /> : <Eye size={15} />}
            {!collapsed && '显示正常连接状态'}
          </button>
        )}
        {problem ? (
          <button type="button" className="eb-connection" data-kind={kind} title={statusTitle}
            aria-label={statusTitle} onClick={() => navigate('monitor')}>{indicator}</button>
        ) : !hidden && (
          <div className="eb-connection" data-kind={kind} role="status" title={statusTitle}
            aria-label={statusTitle}>{indicator}</div>
        )}
        {collapsed ? (
          <button type="button" className="eb-theme-mini" aria-label={themeLabel} title={themeLabel}
            onClick={() => onTheme(light ? 'dark' : 'light')}>
            {light ? <Sun size={16} /> : <Moon size={16} />}
          </button>
        ) : (
          <div className="eb-theme" role="group" aria-label="主题">
            <button type="button" aria-pressed={light} onClick={() => !light && onTheme('light')}>
              <Sun size={12} />浅色
            </button>
            <button type="button" aria-pressed={!light} onClick={() => light && onTheme('dark')}>
              <Moon size={12} />深色
            </button>
          </div>
        )}
      </footer>
    </aside>
  )
}
