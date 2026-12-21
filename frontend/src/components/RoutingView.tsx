import { useEffect, useRef, useState } from 'react'
import { copyText, validCIDR } from '../lib/safety'
import {
  AlertCircle,
  AppWindow,
  BookOpen,
  CheckCircle2,
  Code2,
  Plus,
  RefreshCw,
  Search,
  ShieldBan,
  Split,
  Trash2,
  X,
} from 'lucide-react'
import type {
  BuiltinDomainGroup,
  RouteTestResult,
  RoutingConfig,
  RoutingMode,
  RoutingRule,
  RuleAction,
  RuleMatchType,
} from '../types'

interface Props {
  routing: RoutingConfig
  tunEnabled: boolean
  onUpdateRouting: (mutate: (current: RoutingConfig) => RoutingConfig) => Promise<boolean>
  onChangeMode: (mode: RoutingMode) => void
  onTestDomain: (input: string) => Promise<RouteTestResult>
  onPreviewConfig: () => Promise<string>
  onLoadBuiltinCNDomains: () => Promise<BuiltinDomainGroup[]>
  onListProcesses: () => Promise<string[]>
}

const MATCH_LABELS: Record<RuleMatchType, string> = {
  domain_suffix: '域名后缀',
  domain_keyword: '域名关键词',
  domain: '精确域名',
  ip_cidr: 'IP 网段',
  process_name: '进程名',
}

const ACTION_META: Record<RuleAction, { label: string; short: string; cls: string }> = {
  direct: {
    label: '白名单（直连不走代理）',
    short: '白名单 · 直连',
    cls: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-500/15 dark:text-emerald-300 dark:border-emerald-500/30',
  },
  proxy: {
    label: '黑名单（强制走代理）',
    short: '黑名单 · 代理',
    cls: 'bg-sky-50 text-sky-700 border-sky-200 dark:bg-sky-500/15 dark:text-sky-300 dark:border-sky-500/30',
  },
  block: {
    label: '屏蔽拦截',
    short: '拦截屏蔽',
    cls: 'bg-rose-50 text-rose-600 border-rose-200 dark:bg-rose-500/15 dark:text-rose-300 dark:border-rose-500/30',
  },
}

function cleanInputPreview(matchType: RuleMatchType, raw: string): string {
  let v = raw.trim()
  if (matchType === 'domain' || matchType === 'domain_suffix') {
    v = v.replace(/^https?:\/\//i, '').split('/')[0].replace(/:\d+$/, '')
    v = v.replace(/^\*\./, '').replace(/^\./, '').toLowerCase()
  }
  return v
}

export function RoutingView({
  routing,
  tunEnabled,
  onUpdateRouting,
  onChangeMode,
  onTestDomain,
  onPreviewConfig,
  onLoadBuiltinCNDomains,
  onListProcesses,
}: Props) {
  const [filterAction, setFilterAction] = useState<'all' | RuleAction>('all')
  const [ruleSearch, setRuleSearch] = useState('')
  const [matchType, setMatchType] = useState<RuleMatchType>('domain_suffix')
  const [value, setValue] = useState('')
  const [action, setAction] = useState<RuleAction>('direct')
  const [note, setNote] = useState('')
  const [previewJson, setPreviewJson] = useState<string | null>(null)
  const [previewError, setPreviewError] = useState(false)
  const [previewCopyNotice, setPreviewCopyNotice] = useState('')
  const [builtinGroups, setBuiltinGroups] = useState<BuiltinDomainGroup[] | null>(null)
  const [builtinSearch, setBuiltinSearch] = useState('')
  const [processList, setProcessList] = useState<string[] | null>(null)
  const [processSearch, setProcessSearch] = useState('')
  const [loadingProcesses, setLoadingProcesses] = useState(false)

  const [testInput, setTestInput] = useState('')
  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent)
  const [testResult, setTestResult] = useState<RouteTestResult | null>(null)
  const [ruleError, setRuleError] = useState('')
  const [adding, setAdding] = useState(false)
  const testRevision = useRef(0)
  const routingKey = JSON.stringify(routing)
  useEffect(() => {
    testRevision.current++
    setTestResult(null)
  }, [routingKey, testInput])

  const ruleFinalAction = routing.ruleFinalAction === 'direct' ? 'direct' : 'proxy'
  const isDefaultDirect = routing.mode === 'rule' && ruleFinalAction === 'direct'

  const setDefaultPolicy = (next: 'proxy' | 'direct') => {
    void onUpdateRouting(current => ({ ...current, ruleFinalAction: next }))
    if (next === 'direct') {
      setAction('proxy')
    }
  }

  const openProcessPicker = async () => {
    setLoadingProcesses(true)
    try {
      const list = await onListProcesses()
      setProcessSearch('')
      setProcessList(list)
    } catch {
      setProcessList([])
    } finally {
      setLoadingProcesses(false)
    }
  }

  const toggleFlag = (key: 'bypassLan' | 'bypassCn' | 'blockAds') => {
    void onUpdateRouting(current => ({ ...current, [key]: !current[key] }))
  }

  const addRule = async (e: React.FormEvent) => {
    e.preventDefault()
    const cleaned = cleanInputPreview(matchType, value)
    if (adding) return
    if (!cleaned || (matchType === 'ip_cidr' && !validCIDR(cleaned))) {
      setRuleError(matchType === 'ip_cidr' ? '请输入有效的 IPv4 或 IPv6 网段和前缀长度' : '请输入有效的规则值')
      return
    }
    setRuleError('')
    const newRule: RoutingRule = {
      id: `rule-${Date.now()}`,
      enabled: true,
      matchType,
      value: cleaned,
      action,
      note: note.trim() || undefined,
    }
    setAdding(true)
    try {
      const saved = await onUpdateRouting(current => ({
        ...current,
        customRules: [newRule, ...current.customRules],
      }))
      if (saved) {
        setValue('')
        setNote('')
      }
    } finally {
      setAdding(false)
    }
  }

  const toggleRule = (id: string) => {
    void onUpdateRouting(current => ({
      ...current,
      customRules: current.customRules.map(r => r.id === id ? { ...r, enabled: !r.enabled } : r),
    }))
  }

  const deleteRule = (id: string) => {
    if (!window.confirm('确认删除此分流规则？')) return
    void onUpdateRouting(current => ({
      ...current,
      customRules: current.customRules.filter(r => r.id !== id),
    }))
  }

  const handleTest = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!testInput.trim()) return
    const revision = ++testRevision.current
    setTestResult(null)
    try {
      const res = await onTestDomain(testInput)
      if (revision === testRevision.current) setTestResult(res)
    } catch {
      if (revision === testRevision.current) {
        setTestResult({ action: 'unknown', domain: '', reason: '检测失败，请重试' })
      }
    }
  }

  const openPreview = async () => {
    setPreviewError(false)
    setPreviewCopyNotice('')
    try {
      const txt = await onPreviewConfig()
      setPreviewJson(txt)
    } catch {
      setPreviewError(true)
      setPreviewJson('无法生成安全预览，请检查节点与配置')
    }
  }

  const copyPreview = async () => {
    if (previewJson === null || previewError) return
    try {
      await copyText(previewJson)
      setPreviewCopyNotice('已复制')
    } catch {
      setPreviewCopyNotice('复制失败，请选中预览中的文本手动复制。')
    }
  }

  const openBuiltinList = async (e: React.MouseEvent) => {
    e.stopPropagation()
    try {
      const groups = await onLoadBuiltinCNDomains()
      setBuiltinSearch('')
      setBuiltinGroups(groups)
    } catch {
      setBuiltinGroups([])
    }
  }

  const trimmedBuiltinSearch = builtinSearch.trim().toLowerCase()
  const filteredBuiltinGroups = (builtinGroups ?? [])
    .map((group) => {
      if (!trimmedBuiltinSearch) return group
      const categoryMatched = group.category.toLowerCase().includes(trimmedBuiltinSearch)
      const matchedDomains = categoryMatched
        ? group.domains
        : group.domains.filter((d) => d.toLowerCase().includes(trimmedBuiltinSearch))
      return {
        ...group,
        domains: matchedDomains,
      }
    })
    .filter((group) => group.domains.length > 0)
  const totalBuiltinDomains = (builtinGroups ?? []).reduce((sum, g) => sum + g.domains.length, 0)
  const matchedBuiltinDomains = filteredBuiltinGroups.reduce((sum, g) => sum + g.domains.length, 0)

  const trimmedSearch = ruleSearch.trim().toLowerCase()
  const filteredRules = routing.customRules.filter((r) => {
    if (filterAction !== 'all' && r.action !== filterAction) return false
    if (!trimmedSearch) return true
    return (
      r.value.toLowerCase().includes(trimmedSearch) ||
      (r.note?.toLowerCase().includes(trimmedSearch) ?? false) ||
      MATCH_LABELS[r.matchType].toLowerCase().includes(trimmedSearch) ||
      ACTION_META[r.action].label.toLowerCase().includes(trimmedSearch)
    )
  })

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold text-slate-900 dark:text-slate-100">
            可视化智能分流
          </h2>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            白名单 = 直连不走代理 · 黑名单 = 强制走代理（自定义规则优先级最高，可覆盖内置规则）
          </p>
        </div>
        <button
          onClick={openPreview}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-medium text-slate-700 shadow-2xs transition hover:border-slate-300 hover:text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300 dark:shadow-none dark:hover:border-slate-700 dark:hover:text-slate-100"
        >
          <Code2 className="h-3.5 w-3.5" />
          预览编译配置
        </button>
      </div>

      {/* Mode Hint Banner if user is in Global or Direct mode */}
      {routing.mode !== 'rule' && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-xs text-amber-800 dark:border-amber-500/35 dark:bg-amber-500/10 dark:text-amber-200">
          <div className="flex items-center gap-2">
            <AlertCircle className="h-4 w-4 shrink-0 text-amber-500 dark:text-amber-400" />
            <span>
              {routing.mode === 'global'
                ? '当前处于「全局代理」模式：内置国内直连规则已暂停（仅自定义白名单直连）。若希望百度/国内大厂不走代理，请切回智能分流。'
                : '当前处于「仅直连」模式：分流规则已暂停，所有流量均不经过代理节点。'}
            </span>
          </div>
          <button
            onClick={() => onChangeMode('rule')}
            className="rounded-lg bg-emerald-500 px-3 py-1 font-semibold text-white transition hover:bg-emerald-600 dark:text-slate-950 dark:hover:bg-emerald-400"
          >
            切回智能分流
          </button>
        </div>
      )}

      {/* Default Strategy Switch (only displayed under Intelligent Rule mode) */}
      {routing.mode === 'rule' && (
        <div className="space-y-3 rounded-2xl border border-slate-200/90 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-xs font-semibold text-slate-900 dark:text-slate-100">
              <span>未命中规则时的默认策略</span>
              <span className="rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                仅智能分流生效
              </span>
            </div>
            <span className="text-[11px] text-slate-500 dark:text-slate-400">
              想仅让指定域名或软件走代理？选右侧「默认直连」即可
            </span>
          </div>

          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <button
              type="button"
              onClick={() => setDefaultPolicy('proxy')}
              className={`flex items-center justify-between rounded-xl border px-3.5 py-2.5 text-left transition ${
                ruleFinalAction === 'proxy'
                  ? 'border-emerald-500/70 bg-emerald-50/70 shadow-2xs dark:bg-emerald-500/10 dark:shadow-none'
                  : 'border-slate-200 bg-slate-50/70 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-950/60 dark:hover:border-slate-700'
              }`}
            >
              <div className="pr-3">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-900 dark:text-slate-100">
                  默认走代理
                  <span className="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300">
                    推荐
                  </span>
                </div>
                <div className="mt-0.5 text-[11px] leading-relaxed text-slate-500 dark:text-slate-400">
                  白名单与国内大厂直连，其余未命中网站默认走代理节点
                </div>
              </div>
              {ruleFinalAction === 'proxy' && (
                <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-500 dark:text-emerald-400" />
              )}
            </button>

            <button
              type="button"
              onClick={() => setDefaultPolicy('direct')}
              className={`flex items-center justify-between rounded-xl border px-3.5 py-2.5 text-left transition ${
                ruleFinalAction === 'direct'
                  ? 'border-sky-500/70 bg-sky-50/70 shadow-2xs dark:bg-sky-500/10 dark:shadow-none'
                  : 'border-slate-200 bg-slate-50/70 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-950/60 dark:hover:border-slate-700'
              }`}
            >
              <div className="pr-3">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-900 dark:text-slate-100">
                  默认直连
                  <span className="rounded bg-sky-100 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-500/20 dark:text-sky-300">
                    仅黑名单走代理
                  </span>
                </div>
                <div className="mt-0.5 text-[11px] leading-relaxed text-slate-500 dark:text-slate-400">
                  全部默认直连，只让下方黑名单里的指定域名、IP 或软件走代理
                </div>
              </div>
              {ruleFinalAction === 'direct' && (
                <CheckCircle2 className="h-4 w-4 shrink-0 text-sky-500 dark:text-sky-400" />
              )}
            </button>
          </div>
        </div>
      )}

      {/* Built-in Smart Switches */}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        {[
          {
            key: 'bypassCn' as const,
            title: '国内大厂与大陆网站直连',
            desc: '已内置 geosite-cn + geoip-cn 全量规则集，自动覆盖百度/腾讯/阿里/字节/京东/美团/B站/网易/银行等全部国内网站与大陆 IP',
            active: routing.bypassCn,
          },
          {
            key: 'bypassLan' as const,
            title: '局域网与内网直连',
            desc: '路由器、NAS、公司内网与 192.168.* / 10.* 永不走代理',
            active: routing.bypassLan,
          },
          {
            key: 'blockAds' as const,
            title: '常见广告与追踪拦截',
            desc: '内核层拦截主流广告与统计域名请求',
            active: routing.blockAds,
          },
        ].map((item) => (
          <div
            key={item.key}
            role="button"
            tabIndex={0}
            onClick={() => toggleFlag(item.key)}
            onKeyDown={(e) => {
                if (e.target !== e.currentTarget) return
                if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                toggleFlag(item.key)
              }
            }}
            className={`flex cursor-pointer items-start justify-between rounded-2xl border p-4 text-left transition ${
              item.active
                ? 'border-emerald-500/50 bg-emerald-50/70 shadow-2xs dark:border-emerald-500/40 dark:bg-emerald-500/10 dark:shadow-none'
                : 'border-slate-200 bg-white hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-slate-700'
            }`}
          >
            <div className="pr-3">
              <div className="flex flex-wrap items-center gap-1.5 text-sm font-medium text-slate-900 dark:text-slate-100">
                <span>{item.title}</span>
                {item.key === 'bypassCn' && isDefaultDirect && (
                  <span className="rounded bg-sky-50 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-500/15 dark:text-sky-300">
                    当前默认已全直连
                  </span>
                )}
              </div>
              <div className="mt-1 text-xs leading-relaxed text-slate-500 dark:text-slate-400">
                {item.desc}
              </div>
              {item.key === 'bypassCn' && (
                <button
                  type="button"
                  onClick={(e) => void openBuiltinList(e)}
                  className="mt-2 inline-flex items-center gap-1 rounded-lg border border-emerald-200 bg-white/80 px-2.5 py-1 text-[11px] font-medium text-emerald-700 transition hover:border-emerald-400 hover:bg-white dark:border-emerald-500/35 dark:bg-slate-900/80 dark:text-emerald-300 dark:hover:border-emerald-400/60 dark:hover:bg-slate-900"
                >
                  <BookOpen className="h-3 w-3" />
                  查看内置名单
                </button>
              )}
            </div>
            <span
              className={`shrink-0 rounded-full px-2.5 py-0.5 text-xs font-medium ${
                item.active
                  ? item.key === 'bypassCn' && isDefaultDirect
                    ? 'bg-emerald-500/50 text-white dark:bg-emerald-500/40 dark:text-slate-950'
                    : 'bg-emerald-500 text-white dark:text-slate-950'
                  : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
              }`}
            >
              {item.active ? '开启' : '关闭'}
            </span>
          </div>
        ))}
      </div>

      {/* Domain Route Tester */}
      <form
        onSubmit={handleTest}
        className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-slate-200 bg-white px-4 py-3 shadow-2xs dark:border-slate-800/90 dark:bg-slate-900/50 dark:shadow-none"
      >
        <Search className="h-4 w-4 shrink-0 text-slate-400" />
        <input
          type="text"
          value={testInput}
          onChange={(e) => setTestInput(e.target.value)}
          placeholder="测试任意网站走向，如：www.baidu.com 或 github.com"
          className="min-w-[220px] flex-1 bg-transparent text-xs text-slate-900 placeholder:text-slate-400 focus:outline-none dark:text-slate-100 dark:placeholder:text-slate-500"
        />
        <button
          type="submit"
          className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-700 transition hover:border-emerald-500/50 hover:text-emerald-700 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:text-emerald-300"
        >
            估算域名走向
        </button>
        <p className="w-full text-[11px] leading-relaxed text-slate-500 dark:text-slate-400">仅供参考，未完整模拟广告、外部规则集、IP 和进程规则。实际出站请查看实时诊断。</p>
        {testResult && (
          <div className="flex w-full items-center gap-2 border-t border-slate-100 pt-2.5 text-xs dark:border-slate-800/80">
            <span
              className={`rounded-md border px-2 py-0.5 font-semibold ${
                testResult.action === 'direct'
                  ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/40 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : testResult.action === 'proxy'
                    ? 'border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-500/40 dark:bg-sky-500/15 dark:text-sky-300'
                    : 'border-rose-200 bg-rose-50 text-rose-600 dark:border-rose-500/40 dark:bg-rose-500/15 dark:text-rose-300'
              }`}
            >
              {testResult.action === 'direct'
                ? '直连（不走代理）'
                : testResult.action === 'proxy'
                  ? '走代理节点'
                    : testResult.action === 'block' ? '拦截屏蔽' : '无法判断'}
            </span>
            <span className="font-mono text-slate-800 dark:text-slate-200">{testResult.domain}</span>
            <span className="text-slate-500 dark:text-slate-400">— {testResult.reason}</span>
          </div>
        )}
      </form>

      {/* Add Custom Rule Form */}
      <form
        onSubmit={addRule}
        className="space-y-3 rounded-2xl border border-slate-200/90 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none"
      >
        <fieldset disabled={adding} className="min-w-0 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            <Split className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400" />
            添加自定义白名单 / 黑名单规则
          </div>
          <div className="flex items-center gap-2">
            {matchType === 'process_name' && (
              <button
                type="button"
                disabled={loadingProcesses}
                onClick={() => void openProcessPicker()}
                className="inline-flex items-center gap-1 rounded-lg border border-sky-200 bg-sky-50 px-2.5 py-1 text-[11px] font-medium text-sky-700 transition hover:border-sky-400 hover:bg-sky-100 disabled:opacity-50 dark:border-sky-500/35 dark:bg-sky-500/15 dark:text-sky-300 dark:hover:bg-sky-500/25"
              >
                {loadingProcesses ? (
                  <RefreshCw className="h-3 w-3 animate-spin" />
                ) : (
                  <AppWindow className="h-3 w-3" />
                )}
                选择运行中软件
              </button>
            )}
            <span className="text-[11px] text-slate-400 dark:text-slate-500">
              {matchType === 'process_name'
                ? isMac
                  ? '填写软件进程名（如 Cursor）'
                  : '填写软件可执行文件名（如 Cursor.exe）'
                : '支持直接粘贴完整网址，会自动提取域名'}
            </span>
          </div>
        </div>
        <div className="grid grid-cols-1 gap-2.5 md:grid-cols-12">
          <select
            value={action}
            onChange={(e) => setAction(e.target.value as RuleAction)}
            className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950 md:col-span-3"
          >
            <option value="direct">白名单（直连不走代理）</option>
            <option value="proxy">黑名单（强制走代理）</option>
            <option value="block">屏蔽拦截</option>
          </select>
          <select
            value={matchType}
            onChange={(e) => setMatchType(e.target.value as RuleMatchType)}
            className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:focus:bg-slate-950 md:col-span-2"
          >
            {Object.entries(MATCH_LABELS).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
          <input
            type="text"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder={
              matchType === 'process_name'
                ? isMac
                  ? '例如：Cursor、Google Chrome、git'
                  : '例如：Cursor.exe、chrome.exe、git.exe'
                : matchType === 'ip_cidr'
                  ? '例如：1.1.1.1/32 或 198.18.0.0/16'
                  : '例如：claude.ai 或 company.com'
            }
            className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950 md:col-span-3"
          />
          <input
            type="text"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="备注（可选）"
            className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950 md:col-span-2"
          />
          <button
            type="submit"
            disabled={adding || !value.trim()}
            className="inline-flex items-center justify-center gap-1 rounded-xl bg-emerald-500 px-3 py-2 text-sm font-semibold text-white transition hover:bg-emerald-600 disabled:opacity-50 dark:text-slate-950 dark:hover:bg-emerald-400 md:col-span-2"
          >
            <Plus className="h-4 w-4" />
            添加
          </button>
        </div>
        {matchType === 'process_name' && !tunEnabled && (
          <div className="flex items-center gap-1.5 rounded-lg border border-amber-200/80 bg-amber-50/70 px-3 py-1.5 text-[11px] text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
            <AlertCircle className="h-3.5 w-3.5 shrink-0 text-amber-500 dark:text-amber-400" />
            <span>
              提示：按软件进程名分流（如终端、IDE、游戏或不走系统代理的桌面软件）建议在「一键总览」中开启「TUN 全局接管」。
            </span>
          </div>
        )}
        {ruleError && <p role="alert" className="text-xs text-rose-600">{ruleError}</p>}
        </fieldset>
      </form>

      {/* Filter Pills + Search Input + Rules List */}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex flex-wrap items-center gap-2">
            {(['all', 'direct', 'proxy', 'block'] as const).map((tab) => (
              <button
                key={tab}
                onClick={() => setFilterAction(tab)}
                className={`rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                  filterAction === tab
                    ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-950'
                    : 'border border-slate-200 bg-white text-slate-600 hover:text-slate-900 dark:border-transparent dark:bg-slate-900 dark:text-slate-400 dark:hover:text-slate-100'
                }`}
              >
                {tab === 'all' ? `全部 (${routing.customRules.length})` : ACTION_META[tab].label}
              </button>
            ))}
          </div>

          <div className="relative flex w-full items-center sm:w-64">
            <Search className="pointer-events-none absolute left-3 h-3.5 w-3.5 text-slate-400" />
            <input
              type="text"
              value={ruleSearch}
              onChange={(e) => setRuleSearch(e.target.value)}
              placeholder="搜索规则（域名 / IP / 进程 / 备注）"
              className="w-full rounded-xl border border-slate-200 bg-white py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:outline-none dark:border-slate-800 dark:bg-slate-900 dark:text-slate-100 dark:placeholder:text-slate-500"
            />
            {ruleSearch && (
              <button
                type="button"
                onClick={() => setRuleSearch('')}
                title="清除搜索"
                className="absolute right-2 rounded p-0.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>

        <div className="space-y-2">
          {filteredRules.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-300 bg-white/60 p-8 text-center text-xs text-slate-500 dark:border-slate-800 dark:bg-transparent">
              {trimmedSearch
                ? `未找到匹配「${ruleSearch.trim()}」的自定义规则`
                : '当前分类下暂无自定义规则'}
            </div>
          ) : (
            filteredRules.map((rule) => (
              <div
                key={rule.id}
                className={`flex items-center justify-between rounded-xl border px-4 py-3 transition ${
                  rule.enabled
                    ? 'border-slate-200 bg-white shadow-2xs dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-none'
                    : 'border-slate-200/60 bg-slate-50 opacity-60 dark:border-slate-800/50 dark:bg-slate-950/40'
                }`}
              >
                <div className="flex min-w-0 items-center gap-3">
                  <input
                    type="checkbox"
                    checked={rule.enabled}
                    onChange={() => toggleRule(rule.id)}
                    className="h-4 w-4 rounded accent-emerald-500"
                  />
                  <span
                    className={`shrink-0 rounded-md border px-2 py-0.5 text-[11px] font-medium ${ACTION_META[rule.action].cls}`}
                  >
                    {ACTION_META[rule.action].short}
                  </span>
                  <span className="shrink-0 rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                    {MATCH_LABELS[rule.matchType]}
                  </span>
                  <span className="truncate font-mono text-sm text-slate-900 dark:text-slate-100">
                    {rule.value}
                  </span>
                  {rule.note && (
                    <span className="hidden truncate text-xs text-slate-500 sm:inline">
                      — {rule.note}
                    </span>
                  )}
                </div>
                <button
                  onClick={() => deleteRule(rule.id)}
                  className="ml-2 rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600 dark:text-slate-500 dark:hover:bg-rose-500/15 dark:hover:text-rose-300"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            ))
          )}
        </div>
      </div>

      {/* Running Process Picker Modal */}
      {processList !== null && (
        <div
          data-dismiss onClick={() => setProcessList(null)}
          role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="flex max-h-[80vh] w-full max-w-lg flex-col rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900"
          >
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
              <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                <AppWindow className="h-4 w-4 text-sky-500 dark:text-sky-400" />
                选择本机运行中的软件
                <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  {processList.length}
                </span>
              </div>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={loadingProcesses}
                  onClick={() => void openProcessPicker()}
                  title="刷新进程列表"
                  className="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
                >
                  <RefreshCw className={`h-4 w-4 ${loadingProcesses ? 'animate-spin' : ''}`} />
                </button>
                <button
                  type="button"
                  data-dismiss onClick={() => setProcessList(null)}
                  className="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>

            <div className="border-b border-slate-200/80 bg-slate-50/70 px-5 py-3 dark:border-slate-800 dark:bg-slate-950/40">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={processSearch}
                  onChange={(e) => setProcessSearch(e.target.value)}
                  autoFocus
                  placeholder="搜索软件进程名（如 chrome、cursor、git）"
                  className="w-full rounded-xl border border-slate-200 bg-white py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950"
                />
                {processSearch && (
                  <button
                    type="button"
                    onClick={() => setProcessSearch('')}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            </div>

            <div className="overflow-y-auto p-3">
              {(() => {
                const q = processSearch.trim().toLowerCase()
                const matched = q
                  ? processList.filter((p) => p.toLowerCase().includes(q))
                  : processList
                if (matched.length === 0) {
                  return (
                    <div className="py-8 text-center text-xs text-slate-500 dark:text-slate-400">
                      {isMac
                        ? '未找到匹配的运行中进程，可直接手动输入如 example'
                        : '未找到匹配的运行中进程，可直接手动输入如 example.exe'}
                    </div>
                  )
                }
                return (
                  <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                    {matched.map((proc) => (
                      <button
                        key={proc}
                        type="button"
                        onClick={() => {
                          setValue(proc)
                          setProcessList(null)
                        }}
                        className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50/70 px-3 py-2 text-left font-mono text-xs text-slate-800 transition hover:border-emerald-500/60 hover:bg-emerald-50/70 hover:text-emerald-700 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-200 dark:hover:border-emerald-500/50 dark:hover:bg-emerald-500/10 dark:hover:text-emerald-300"
                      >
                        <span className="truncate">{proc}</span>
                        <Plus className="h-3.5 w-3.5 shrink-0 opacity-60" />
                      </button>
                    ))}
                  </div>
                )
              })()}
            </div>
          </div>
        </div>
      )}

      {/* Built-in CN Direct Domain List Modal */}
      {builtinGroups !== null && (
        <div
          data-dismiss onClick={() => setBuiltinGroups(null)}
          role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="flex max-h-[84vh] w-full max-w-3xl flex-col rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900"
          >
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
              <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                <BookOpen className="h-4 w-4 text-emerald-500 dark:text-emerald-400" />
                内置国内大厂与大陆网站直连名单
                <span className="rounded-md bg-emerald-50 px-2 py-0.5 font-mono text-[11px] font-medium text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
                  {trimmedBuiltinSearch
                    ? `${matchedBuiltinDomains} / ${totalBuiltinDomains} 项`
                    : `显式域名 ${totalBuiltinDomains} 项`}
                </span>
              </div>
              <button
                type="button"
                data-dismiss onClick={() => setBuiltinGroups(null)}
                className="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-3 border-b border-slate-200/80 bg-slate-50/70 px-5 py-3 dark:border-slate-800 dark:bg-slate-950/40">
              <div className="space-y-1 text-xs leading-relaxed text-slate-600 dark:text-slate-300">
                <div>
                  • <strong className="text-slate-800 dark:text-slate-100">第一层（全量规则集）</strong>
                  ：内嵌官方 <code className="rounded bg-slate-200/70 px-1 py-0.5 font-mono text-[11px] dark:bg-slate-800">geosite-cn.srs</code>（数万条国内域名）+ <code className="rounded bg-slate-200/70 px-1 py-0.5 font-mono text-[11px] dark:bg-slate-800">geoip-cn.srs</code>（大陆 IP 网段）。
                </div>
                <div>
                  • <strong className="text-slate-800 dark:text-slate-100">第二层（显式直连兜底表）</strong>
                  ：以下高频大厂与 CDN 域名清单同时用于国内 DNS 直连解析与直连路由匹配（含子域名）。
                </div>
              </div>

              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={builtinSearch}
                  onChange={(e) => setBuiltinSearch(e.target.value)}
                  placeholder="搜索内置直连域名或分类（如 qq.com、腾讯、deepseek、aliyun）"
                  className="w-full rounded-xl border border-slate-200 bg-white py-1.5 pl-8 pr-8 text-xs text-slate-900 placeholder:text-slate-400 focus:border-emerald-500 focus:bg-white focus:outline-none dark:border-slate-800 dark:bg-slate-950 dark:text-slate-100 dark:placeholder:text-slate-500 dark:focus:bg-slate-950"
                />
                {builtinSearch && (
                  <button
                    type="button"
                    onClick={() => setBuiltinSearch('')}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            </div>

            <div className="space-y-4 overflow-y-auto p-5">
              {filteredBuiltinGroups.length === 0 ? (
                <div className="rounded-xl border border-dashed border-slate-300 py-8 text-center text-xs text-slate-500 dark:border-slate-700 dark:text-slate-400">
                  未在内置显式名单中找到匹配「{builtinSearch.trim()}」的域名（仍可能已包含在官方全量 geosite-cn.srs 规则集中）
                </div>
              ) : (
                filteredBuiltinGroups.map((group) => (
                  <div key={group.category} className="space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-semibold text-slate-800 dark:text-slate-200">
                        {group.category}
                      </span>
                      <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                        {group.domains.length}
                      </span>
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {group.domains.map((domain) => (
                        <span
                          key={domain}
                          className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 font-mono text-[11px] text-slate-700 dark:border-slate-800 dark:bg-slate-950/70 dark:text-slate-300"
                        >
                          .{domain}
                        </span>
                      ))}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}

      {/* Compiled sing-box JSON Preview Modal */}
      {previewJson !== null && (
        <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-6 backdrop-blur-sm dark:bg-slate-950/80">
          <div className="flex max-h-[80vh] w-full max-w-3xl flex-col rounded-2xl border border-slate-200 bg-white shadow-2xl dark:border-slate-800 dark:bg-slate-900">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
              <div className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                <ShieldBan className="h-4 w-4 text-emerald-500 dark:text-emerald-400" />
              sing-box 配置预览（已隐藏敏感字段）
              </div>
              <button
                data-dismiss onClick={() => setPreviewJson(null)}
                className="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-slate-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <pre className="overflow-auto bg-slate-50 p-5 font-mono text-xs leading-relaxed text-slate-800 dark:bg-transparent dark:text-emerald-200/90">
              {previewJson}
            </pre>
            {!previewError && (
              <div className="flex items-center gap-3 px-5 py-3 text-xs">
                <button type="button" className="rounded border px-3 py-1.5" onClick={() => void copyPreview()}>复制预览</button>
                <span role="status">{previewCopyNotice}</span>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
