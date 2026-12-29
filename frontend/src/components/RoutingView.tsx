import { useEffect, useRef, useState } from 'react'
import { copyText, validCIDR } from '../lib/safety'
import {
  AlertCircle,
  AppWindow,
  BookOpen,
  Code2,
  Plus,
  RefreshCw,
  Search,
  ShieldBan,
  Trash2,
  X,
} from 'lucide-react'
import { ServiceRoutesCard } from './ServiceRoutesCard'
import type {
  BuiltinDomainGroup,
  NodeItem,
  RouteTestResult,
  RoutingConfig,
  RoutingMode,
  RoutingRule,
  RuleAction,
  RuleMatchType,
  ServicePreset,
} from '../types'

interface Props {
  routing: RoutingConfig
  tunEnabled: boolean
  nodes: NodeItem[]
  selectedNodeName: string
  onUpdateRouting: (mutate: (current: RoutingConfig) => RoutingConfig) => Promise<boolean>
  onChangeMode: (mode: RoutingMode) => void
  onTestDomain: (input: string) => Promise<RouteTestResult>
  onPreviewConfig: () => Promise<string>
  onLoadBuiltinCNDomains: () => Promise<BuiltinDomainGroup[]>
  onLoadServicePresets: () => Promise<ServicePreset[]>
  onSetServiceRouteNode: (serviceId: string, nodeId: string) => Promise<boolean>
  onListProcesses: () => Promise<string[]>
}

const MATCH_LABELS: Record<RuleMatchType, string> = {
  domain_suffix: '域名后缀',
  domain_keyword: '域名关键词',
  domain: '精确域名',
  ip_cidr: 'IP 网段',
  process_name: '进程名',
}

const ACTION_LABELS: Record<RuleAction, string> = {
  proxy: '强制代理',
  direct: '强制直连',
  block: '屏蔽拦截',
}

const PRESET_CARDS: { id: RoutingMode; name: string; desc: string }[] = [
  {
    id: 'rule',
    name: '智能分流',
    desc: '国内网站与局域网自动直连，海外常用服务走代理加速，日常推荐。',
  },
  {
    id: 'global',
    name: '全局代理',
    desc: '全部网络流量统一经由当前代理节点转发，适合特殊海外网络环境。',
  },
  {
    id: 'direct',
    name: '仅直连',
    desc: '所有流量直接访问本地网络，保留内核在线便于随时快速切回。',
  },
]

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
  nodes,
  selectedNodeName,
  onUpdateRouting,
  onChangeMode,
  onTestDomain,
  onPreviewConfig,
  onLoadBuiltinCNDomains,
  onLoadServicePresets,
  onSetServiceRouteNode,
  onListProcesses,
}: Props) {
  const [showAddRule, setShowAddRule] = useState(false)
  const [filterAction, setFilterAction] = useState<'all' | RuleAction>('all')
  const [ruleSearch, setRuleSearch] = useState('')
  const [matchType, setMatchType] = useState<RuleMatchType>('domain_suffix')
  const [value, setValue] = useState('')
  const [action, setAction] = useState<RuleAction>('proxy')
  const [note, setNote] = useState('')
  const [previewJson, setPreviewJson] = useState<string | null>(null)
  const [previewError, setPreviewError] = useState(false)
  const [previewCopyNotice, setPreviewCopyNotice] = useState('')
  const [builtinGroups, setBuiltinGroups] = useState<BuiltinDomainGroup[] | null>(null)
  const [servicePresets, setServicePresets] = useState<ServicePreset[]>([])
  const [catalogTab, setCatalogTab] = useState<'services' | 'cn'>('services')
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

  const setDefaultPolicy = (next: 'proxy' | 'direct') => {
    void onUpdateRouting((current) => ({ ...current, ruleFinalAction: next }))
    if (next === 'direct') setAction('proxy')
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
    void onUpdateRouting((current) => ({ ...current, [key]: !current[key] }))
  }

  const addRule = async (e: React.FormEvent) => {
    e.preventDefault()
    const cleaned = cleanInputPreview(matchType, value)
    if (adding) return
    if (!cleaned || (matchType === 'ip_cidr' && !validCIDR(cleaned))) {
      setRuleError(
        matchType === 'ip_cidr' ? '请输入有效的 IPv4 或 IPv6 网段和前缀长度' : '请输入有效的规则值',
      )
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
      const saved = await onUpdateRouting((current) => ({
        ...current,
        customRules: [newRule, ...current.customRules],
      }))
      if (saved) {
        setValue('')
        setNote('')
        setShowAddRule(false)
      }
    } finally {
      setAdding(false)
    }
  }

  const toggleRule = (id: string) => {
    void onUpdateRouting((current) => ({
      ...current,
      customRules: current.customRules.map((r) => (r.id === id ? { ...r, enabled: !r.enabled } : r)),
    }))
  }

  const deleteRule = (id: string) => {
    if (!window.confirm('确认删除此分流规则？')) return
    void onUpdateRouting((current) => ({
      ...current,
      customRules: current.customRules.filter((r) => r.id !== id),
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

  useEffect(() => {
    void onLoadServicePresets()
      .then((presets) => setServicePresets(presets))
      .catch(() => setServicePresets([]))
  }, [onLoadServicePresets])

  const openBuiltinList = async (e: React.MouseEvent) => {
    e.stopPropagation()
    try {
      const [groups, presets] = await Promise.all([onLoadBuiltinCNDomains(), onLoadServicePresets()])
      setBuiltinSearch('')
      setCatalogTab('services')
      setServicePresets(presets)
      setBuiltinGroups(groups)
    } catch {
      setBuiltinGroups([])
    }
  }

  const trimmedBuiltinSearch = builtinSearch.trim().toLowerCase()
  const filteredServicePresets = servicePresets
    .map((preset) => {
      if (!trimmedBuiltinSearch) return preset
      const nameMatched =
        preset.name.toLowerCase().includes(trimmedBuiltinSearch) ||
        preset.id.toLowerCase().includes(trimmedBuiltinSearch) ||
        preset.badge.toLowerCase().includes(trimmedBuiltinSearch)
      const matchedDomains = nameMatched
        ? preset.domains
        : preset.domains.filter((d) => d.toLowerCase().includes(trimmedBuiltinSearch))
      return { ...preset, domains: matchedDomains }
    })
    .filter((preset) => preset.domains.length > 0 || preset.name.toLowerCase().includes(trimmedBuiltinSearch))
  const filteredBuiltinGroups = (builtinGroups ?? [])
    .map((group) => {
      if (!trimmedBuiltinSearch) return group
      const categoryMatched = group.category.toLowerCase().includes(trimmedBuiltinSearch)
      const matchedDomains = categoryMatched
        ? group.domains
        : group.domains.filter((d) => d.toLowerCase().includes(trimmedBuiltinSearch))
      return { ...group, domains: matchedDomains }
    })
    .filter((group) => group.domains.length > 0)
  const totalBuiltinDomains = (builtinGroups ?? []).reduce((sum, g) => sum + g.domains.length, 0)
  const matchedBuiltinDomains = filteredBuiltinGroups.reduce((sum, g) => sum + g.domains.length, 0)

  const countByAction = {
    proxy: routing.customRules.filter((r) => r.action === 'proxy').length,
    direct: routing.customRules.filter((r) => r.action === 'direct').length,
    block: routing.customRules.filter((r) => r.action === 'block').length,
  }

  const trimmedSearch = ruleSearch.trim().toLowerCase()
  const filteredRules = routing.customRules.filter((r) => {
    if (filterAction !== 'all' && r.action !== filterAction) return false
    if (!trimmedSearch) return true
    return (
      r.value.toLowerCase().includes(trimmedSearch) ||
      (r.note?.toLowerCase().includes(trimmedSearch) ?? false) ||
      MATCH_LABELS[r.matchType].toLowerCase().includes(trimmedSearch) ||
      ACTION_LABELS[r.action].toLowerCase().includes(trimmedSearch)
    )
  })

  return (
    <div className="space-y-4">
      {/* Header Action Row */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <p className="text-xs" style={{ color: 'var(--eb-ink-sub)' }}>
          自定义规则优先级最高，添加后即时编译生效，无需手写 JSON
        </p>
        <button type="button" onClick={openPreview} className="eb-link-clean inline-flex items-center gap-1 text-[11.5px]">
          <Code2 className="h-3 w-3" />
          预览编译配置
        </button>
      </div>

      {/* Collapsible Inline Add Custom Rule Panel */}
      {showAddRule && (
        <form
          onSubmit={addRule}
          className="eb-enter space-y-2.5 rounded-[12px] border-[1.5px] p-4 shadow-sm"
          style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-edge)' }}
        >
          <fieldset disabled={adding} className="min-w-0 space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
                新增自定义分流规则
              </span>
              <div className="flex items-center gap-2">
                {matchType === 'process_name' && (
                  <button
                    type="button"
                    disabled={loadingProcesses}
                    onClick={() => void openProcessPicker()}
                    className="eb-btn-ghost"
                    style={{ padding: '4px 10px', fontSize: '11.5px' }}
                  >
                    {loadingProcesses ? (
                      <RefreshCw className="h-3 w-3 animate-spin" />
                    ) : (
                      <AppWindow className="h-3 w-3" />
                    )}
                    选择运行中软件
                  </button>
                )}
                <span className="text-[11px]" style={{ color: 'var(--eb-ink-muted)' }}>
                  {matchType === 'process_name'
                    ? isMac
                      ? '填写进程名（如 Cursor）'
                      : '填写可执行文件名（如 Cursor.exe）'
                    : '添加后即时生效，支持粘贴完整网址'}
                </span>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <select
                aria-label="规则动作"
                value={action}
                onChange={(e) => setAction(e.target.value as RuleAction)}
                className="eb-sel"
              >
                <option value="proxy">强制代理</option>
                <option value="direct">强制直连</option>
                <option value="block">屏蔽拦截</option>
              </select>
              <select
                aria-label="匹配类型"
                value={matchType}
                onChange={(e) => setMatchType(e.target.value as RuleMatchType)}
                className="eb-sel"
              >
                {Object.entries(MATCH_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
              <input
                type="text"
                autoFocus
                value={value}
                onChange={(e) => setValue(e.target.value)}
                placeholder={
                  matchType === 'process_name'
                    ? isMac
                      ? '例如：Cursor、git'
                      : '例如：Cursor.exe、chrome.exe'
                    : matchType === 'ip_cidr'
                      ? '例如：1.1.1.1/32 或 198.18.0.0/16'
                      : '输入域名或进程名，如 claude.ai / Cursor.exe'
                }
                className="eb-inp min-w-[200px] flex-1"
              />
              <input
                type="text"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="备注（可选）"
                className="eb-inp w-40"
              />
              <button type="submit" disabled={adding || !value.trim()} className="eb-btn-solid">
                添加
              </button>
              <button
                type="button"
                onClick={() => {
                  setShowAddRule(false)
                  setRuleError('')
                }}
                className="eb-btn-ghost"
              >
                取消
              </button>
            </div>

            {matchType === 'process_name' && !tunEnabled && (
              <div
                className="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[11px]"
                style={{ background: 'var(--eb-warn-soft)', color: 'var(--eb-warn-ink)' }}
              >
                <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                <span>按软件进程名分流建议在「一键总览」中开启「TUN 全局」。</span>
              </div>
            )}
            {ruleError && (
              <p role="alert" className="text-xs" style={{ color: 'var(--eb-danger-ink, var(--eb-danger))' }}>
                {ruleError}
              </p>
            )}
          </fieldset>
        </form>
      )}

      {/* 3 Strategy Preset Cards */}
      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-3">
        {PRESET_CARDS.map((card) => {
          const active = routing.mode === card.id
          return (
            <button
              key={card.id}
              type="button"
              aria-pressed={active}
              onClick={() => onChangeMode(card.id)}
              className={`rounded-[12px] border-[1.5px] p-3.5 text-left transition ${
                active ? 'eb-selected-card' : ''
              }`}
              style={
                active
                  ? undefined
                  : {
                      background: 'var(--eb-surface-2)',
                      borderColor: 'transparent',
                    }
              }
            >
              <div className="mb-1.5 flex items-center justify-between gap-2">
                <span className="text-[13.5px] font-bold" style={{ color: 'var(--eb-ink)' }}>
                  {card.name}
                </span>
                <span
                  className="rounded-full px-2 py-0.5 text-[10.5px] font-semibold"
                  style={
                    active
                      ? { background: 'var(--eb-act-bg)', color: 'var(--eb-act-ink)' }
                      : { background: 'var(--eb-surface-3)', color: 'var(--eb-ink-sub)' }
                  }
                >
                  {active ? '生效中' : '未启用'}
                </span>
              </div>
              <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--eb-ink-sub)' }}>
                {card.desc}
              </p>
            </button>
          )
        })}
      </div>

      <ServiceRoutesCard
        routing={routing}
        nodes={nodes}
        selectedNodeName={selectedNodeName}
        presets={servicePresets}
        onUpdateRouting={onUpdateRouting}
        onSetServiceRouteNode={onSetServiceRouteNode}
      />

      {/* Instant Route Hit Tester Single-Line Bar */}
      <form
        onSubmit={handleTest}
        className="eb-card space-y-2"
        style={{ padding: '11px 14px' }}
      >
        <div className="flex flex-wrap items-center gap-2">
          <span className="shrink-0 text-[12.5px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
            路由命中检测
          </span>
          <input
            type="text"
            value={testInput}
            onChange={(e) => setTestInput(e.target.value)}
            placeholder="测试任意网站走向，如：www.baidu.com 或 github.com"
            className="eb-inp min-w-[200px] flex-1"
            style={{ height: '32px', fontSize: '12px' }}
          />
          <button type="submit" className="eb-btn-ghost" style={{ padding: '5px 12px' }}>
            估算域名走向
          </button>
          {testResult && (
            <span
              className="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-semibold"
              style={{
                background: 'var(--eb-surface)',
                borderColor: 'var(--eb-border-strong)',
                color: 'var(--eb-ink)',
              }}
            >
              <span
                className="inline-block size-1.5 rounded-full"
                style={{
                  background:
                    testResult.action === 'proxy'
                      ? 'var(--eb-live)'
                      : testResult.action === 'block'
                        ? 'var(--eb-danger)'
                        : 'var(--eb-ink-muted)',
                }}
              />
              {testResult.serviceName ? (
                <span className="font-normal">{testResult.reason}</span>
              ) : (
                <>
                  {testResult.action === 'direct'
                    ? '直连（不走代理）'
                    : testResult.action === 'proxy'
                      ? '走代理节点'
                      : testResult.action === 'block'
                        ? '拦截屏蔽'
                        : '无法判断'}
                  {testResult.domain && <span className="font-mono font-normal">{testResult.domain}</span>}
                  <span className="font-normal" style={{ color: 'var(--eb-ink-sub)' }}>
                    · {testResult.reason}
                  </span>
                </>
              )}
            </span>
          )}
        </div>
        <p className="text-[11px] leading-relaxed" style={{ color: 'var(--eb-ink-muted)' }}>
          仅供参考，未完整模拟广告、外部规则集、IP 和进程规则。实际出站请查看实时诊断。
        </p>
      </form>

      {/* Built-in Switches + Default Final Policy (Compact Swiss Strip) */}
      <div className="eb-card space-y-2.5" style={{ padding: '11px 15px' }}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
            内置分流开关
          </span>
          <button
            type="button"
            onClick={(e) => void openBuiltinList(e)}
            className="eb-link-clean inline-flex items-center gap-1 text-[11.5px]"
          >
            <BookOpen className="h-3 w-3" />
            查看内置名单
          </button>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-4 text-xs">
          <label className="inline-flex cursor-pointer items-center gap-2 font-medium" style={{ color: 'var(--eb-ink)' }}>
            <input
              type="checkbox"
              className="eb-switch-input"
              checked={routing.bypassCn}
              onChange={() => toggleFlag('bypassCn')}
            />
            国内大厂直连
          </label>

          <label className="inline-flex cursor-pointer items-center gap-2 font-medium" style={{ color: 'var(--eb-ink)' }}>
            <input
              type="checkbox"
              className="eb-switch-input"
              checked={routing.bypassLan}
              onChange={() => toggleFlag('bypassLan')}
            />
            局域网直连
          </label>

          <label className="inline-flex cursor-pointer items-center gap-2 font-medium" style={{ color: 'var(--eb-ink)' }}>
            <input
              type="checkbox"
              className="eb-switch-input"
              checked={routing.blockAds}
              onChange={() => toggleFlag('blockAds')}
            />
            广告拦截
          </label>
        </div>

        {routing.mode === 'rule' && (
          <div className="flex items-center gap-2 text-xs">
            <span style={{ color: 'var(--eb-ink-muted)' }}>未命中默认</span>
            <div className="eb-seg" role="group" aria-label="未命中默认策略">
              <button
                type="button"
                aria-pressed={ruleFinalAction === 'proxy'}
                onClick={() => setDefaultPolicy('proxy')}
              >
                走代理
              </button>
              <button
                type="button"
                aria-pressed={ruleFinalAction === 'direct'}
                onClick={() => setDefaultPolicy('direct')}
              >
                直连
              </button>
            </div>
          </div>
        )}
        </div>
      </div>

      {/* Custom Rules Card */}
      <div className="eb-card space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <span className="text-[13px] font-semibold" style={{ color: 'var(--eb-ink)' }}>
            自定义规则列表
          </span>
          <button
            type="button"
            aria-expanded={showAddRule}
            onClick={() => setShowAddRule((v) => !v)}
            className="eb-btn-solid"
          >
            + 添加自定义规则
          </button>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="eb-seg flex-wrap" role="group" aria-label="规则分类">
            <button
              type="button"
              aria-pressed={filterAction === 'all'}
              onClick={() => setFilterAction('all')}
            >
              全部 ({routing.customRules.length})
            </button>
            <button
              type="button"
              aria-pressed={filterAction === 'proxy'}
              onClick={() => setFilterAction('proxy')}
            >
              强制代理 ({countByAction.proxy})
            </button>
            <button
              type="button"
              aria-pressed={filterAction === 'direct'}
              onClick={() => setFilterAction('direct')}
            >
              强制直连 ({countByAction.direct})
            </button>
            <button
              type="button"
              aria-pressed={filterAction === 'block'}
              onClick={() => setFilterAction('block')}
            >
              屏蔽拦截 ({countByAction.block})
            </button>
          </div>

          <div className="flex items-center gap-2.5">
            <div className="relative flex w-52 items-center">
              <Search
                className="pointer-events-none absolute left-2.5 h-3.5 w-3.5"
                style={{ color: 'var(--eb-ink-muted)' }}
              />
              <input
                type="text"
                value={ruleSearch}
                onChange={(e) => setRuleSearch(e.target.value)}
                placeholder="筛选规则或备注…"
                className="eb-inp w-full"
                style={{ height: '30px', paddingLeft: '28px', paddingRight: '26px', fontSize: '12px' }}
              />
              {ruleSearch && (
                <button
                  type="button"
                  onClick={() => setRuleSearch('')}
                  title="清除搜索"
                  className="absolute right-1.5 rounded p-0.5"
                  style={{ color: 'var(--eb-ink-muted)' }}
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
            <span className="hidden text-[11px] lg:inline" style={{ color: 'var(--eb-ink-muted)' }}>
              内置 geosite-cn + geoip-cn
            </span>
          </div>
        </div>

        <div className="flex flex-col gap-1.5">
          {filteredRules.length === 0 ? (
            <div
              className="rounded-xl border border-dashed py-8 text-center text-xs"
              style={{ borderColor: 'var(--eb-border-strong)', color: 'var(--eb-ink-muted)' }}
            >
              {trimmedSearch
                ? `未找到匹配「${ruleSearch.trim()}」的自定义规则`
                : '当前分类下暂无自定义规则，点击右上角「+ 添加自定义规则」新增'}
            </div>
          ) : (
            filteredRules.map((rule) => (
              <div
                key={rule.id}
                className="flex items-center justify-between gap-3 rounded-[10px] border px-3.5 py-2.5 text-[12.5px] transition"
                style={{
                  background: 'var(--eb-surface)',
                  borderColor: 'var(--eb-border)',
                  opacity: rule.enabled ? 1 : 0.55,
                }}
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <span
                    className={
                      rule.action === 'proxy'
                        ? 'eb-badge-proxy'
                        : rule.action === 'block'
                          ? 'eb-badge-err'
                          : 'eb-badge-direct'
                    }
                  >
                    {ACTION_LABELS[rule.action]}
                  </span>
                  <span
                    className="shrink-0 rounded border px-1.5 py-0.5 text-[11px] font-medium"
                    style={{
                      background: 'var(--eb-surface-2)',
                      borderColor: 'var(--eb-border)',
                      color: 'var(--eb-ink-sub)',
                    }}
                  >
                    {MATCH_LABELS[rule.matchType]}
                  </span>
                  <span className="truncate font-mono font-semibold" style={{ color: 'var(--eb-ink)' }}>
                    {rule.value}
                  </span>
                  {rule.note && (
                    <span className="hidden truncate text-[11.5px] sm:inline" style={{ color: 'var(--eb-ink-muted)' }}>
                      {rule.note}
                    </span>
                  )}
                </div>

                <div className="flex shrink-0 items-center gap-4">
                  <input
                    type="checkbox"
                    aria-label={`启用规则 ${rule.value}`}
                    checked={rule.enabled}
                    onChange={() => toggleRule(rule.id)}
                    className="eb-switch-input"
                  />
                  <button
                    type="button"
                    onClick={() => deleteRule(rule.id)}
                    title="删除规则"
                    aria-label={`删除规则 ${rule.value}`}
                    className="inline-flex h-7 w-7 items-center justify-center rounded-lg transition hover:bg-[var(--eb-danger-soft)] hover:text-[var(--eb-danger-ink)]"
                    style={{ color: 'var(--eb-ink-muted)' }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </div>

      {/* Running Process Picker Modal */}
      {processList !== null && (
        <div
          data-dismiss
          onClick={() => setProcessList(null)}
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="flex max-h-[80vh] w-full max-w-lg flex-col rounded-2xl border shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div
              className="flex items-center justify-between border-b px-5 py-3.5"
              style={{ borderColor: 'var(--eb-border)' }}
            >
              <div className="flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--eb-ink)' }}>
                <AppWindow className="h-4 w-4" />
                选择本机运行中的软件
                <span className="eb-kbd">{processList.length}</span>
              </div>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={loadingProcesses}
                  onClick={() => void openProcessPicker()}
                  title="刷新进程列表"
                  className="rounded-lg p-1"
                  style={{ color: 'var(--eb-ink-muted)' }}
                >
                  <RefreshCw className={`h-4 w-4 ${loadingProcesses ? 'animate-spin' : ''}`} />
                </button>
                <button
                  type="button"
                  data-dismiss
                  onClick={() => setProcessList(null)}
                  className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                  style={{ color: 'var(--eb-ink-muted)' }}
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>

            <div className="border-b px-5 py-3" style={{ borderColor: 'var(--eb-border)' }}>
              <input
                type="text"
                value={processSearch}
                onChange={(e) => setProcessSearch(e.target.value)}
                autoFocus
                placeholder="搜索软件进程名（如 chrome、cursor、git）"
                className="eb-inp w-full"
              />
            </div>

            <div className="overflow-y-auto p-3">
              {(() => {
                const q = processSearch.trim().toLowerCase()
                const matched = q
                  ? processList.filter((p) => p.toLowerCase().includes(q))
                  : processList
                if (matched.length === 0) {
                  return (
                    <div className="py-8 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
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
                        className="flex items-center justify-between rounded-xl border px-3 py-2 text-left font-mono text-xs transition"
                        style={{
                          background: 'var(--eb-surface-2)',
                          borderColor: 'var(--eb-border)',
                          color: 'var(--eb-ink)',
                        }}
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
          data-dismiss
          onClick={() => setBuiltinGroups(null)}
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="flex max-h-[84vh] w-full max-w-3xl flex-col rounded-2xl border shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div
              className="flex items-center justify-between border-b px-5 py-3.5"
              style={{ borderColor: 'var(--eb-border)' }}
            >
              <div className="flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--eb-ink)' }}>
                <BookOpen className="h-4 w-4" />
                查看内置名单
                <span className="eb-kbd">
                  {catalogTab === 'services'
                    ? `${filteredServicePresets.length} / ${servicePresets.length || 11} 组`
                    : trimmedBuiltinSearch
                      ? `${matchedBuiltinDomains} / ${totalBuiltinDomains} 项`
                      : `显式域名 ${totalBuiltinDomains} 项`}
                </span>
              </div>
              <button
                type="button"
                data-dismiss
                onClick={() => setBuiltinGroups(null)}
                className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                style={{ color: 'var(--eb-ink-muted)' }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-2.5 border-b px-5 py-3" style={{ borderColor: 'var(--eb-border)' }}>
              <div className="eb-seg" role="tablist" aria-label="内置名单分类">
                <button
                  type="button"
                  role="tab"
                  aria-selected={catalogTab === 'services'}
                  aria-pressed={catalogTab === 'services'}
                  onClick={() => setCatalogTab('services')}
                >
                  专属服务预设（{servicePresets.length || 11} 组）
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={catalogTab === 'cn'}
                  aria-pressed={catalogTab === 'cn'}
                  onClick={() => setCatalogTab('cn')}
                >
                  国内直连名单
                </button>
              </div>
              {catalogTab === 'cn' && (
                <div className="space-y-1 text-xs leading-relaxed" style={{ color: 'var(--eb-ink-sub)' }}>
                  <div>
                    • <strong style={{ color: 'var(--eb-ink)' }}>第一层（全量规则集）</strong>：内嵌官方{' '}
                    <code className="eb-kbd">geosite-cn.srs</code> + <code className="eb-kbd">geoip-cn.srs</code>
                  </div>
                  <div>
                    • <strong style={{ color: 'var(--eb-ink)' }}>第二层（显式直连兜底表）</strong>：高频国内大厂与 CDN 域名清单（含子域名）。
                  </div>
                </div>
              )}
              <input
                type="text"
                value={builtinSearch}
                onChange={(e) => setBuiltinSearch(e.target.value)}
                placeholder={catalogTab === 'services' ? '搜索服务名或域名（如 ChatGPT、youtube.com）' : '搜索内置直连域名或分类（如 qq.com、腾讯、aliyun）'}
                className="eb-inp w-full"
              />
            </div>

            <div className="space-y-4 overflow-y-auto p-5">
              {catalogTab === 'services' ? (
                filteredServicePresets.length === 0 ? (
                  <div className="py-8 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
                    未找到匹配「{builtinSearch.trim()}」的专属服务预设
                  </div>
                ) : (
                  filteredServicePresets.map((preset) => (
                    <div key={preset.id} className="space-y-2">
                      <div className="flex items-center justify-between text-xs">
                        <span className="inline-flex items-center gap-2 font-semibold" style={{ color: 'var(--eb-ink)' }}>
                          <span className="eb-scene-badge eb-scene-badge-sm">{preset.badge}</span>
                          {preset.name}
                        </span>
                        <span className="eb-kbd">{preset.domains.length}</span>
                      </div>
                      <div className="flex flex-wrap gap-1.5">
                        {preset.domains.map((domain) => (
                          <span
                            key={domain}
                            className="rounded-md border px-2 py-0.5 font-mono text-[11px]"
                            style={{
                              background: 'var(--eb-surface-2)',
                              borderColor: 'var(--eb-border)',
                              color: 'var(--eb-ink-sub)',
                            }}
                          >
                            .{domain}
                          </span>
                        ))}
                      </div>
                    </div>
                  ))
                )
              ) : filteredBuiltinGroups.length === 0 ? (
                <div className="py-8 text-center text-xs" style={{ color: 'var(--eb-ink-muted)' }}>
                  未在内置显式名单中找到匹配「{builtinSearch.trim()}」的域名
                </div>
              ) : (
                filteredBuiltinGroups.map((group) => (
                  <div key={group.category} className="space-y-2">
                    <div className="flex items-center justify-between text-xs">
                      <span className="font-semibold" style={{ color: 'var(--eb-ink)' }}>
                        {group.category}
                      </span>
                      <span className="eb-kbd">{group.domains.length}</span>
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {group.domains.map((domain) => (
                        <span
                          key={domain}
                          className="rounded-md border px-2 py-0.5 font-mono text-[11px]"
                          style={{
                            background: 'var(--eb-surface-2)',
                            borderColor: 'var(--eb-border)',
                            color: 'var(--eb-ink-sub)',
                          }}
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
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-6 backdrop-blur-xs"
        >
          <div
            className="flex max-h-[80vh] w-full max-w-3xl flex-col rounded-2xl border shadow-2xl"
            style={{ background: 'var(--eb-surface)', borderColor: 'var(--eb-border-strong)' }}
          >
            <div
              className="flex items-center justify-between border-b px-5 py-3.5"
              style={{ borderColor: 'var(--eb-border)' }}
            >
              <div className="flex items-center gap-2 text-sm font-semibold" style={{ color: 'var(--eb-ink)' }}>
                <ShieldBan className="h-4 w-4" />
                sing-box 配置预览（已隐藏敏感字段）
              </div>
              <button
                data-dismiss
                onClick={() => setPreviewJson(null)}
                className="rounded-lg p-1 transition hover:bg-[var(--eb-surface-hover)] hover:text-[var(--eb-ink)]"
                style={{ color: 'var(--eb-ink-muted)' }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <pre
              className="overflow-auto p-5 font-mono text-xs leading-relaxed"
              style={{ background: 'var(--eb-surface-2)', color: 'var(--eb-ink)' }}
            >
              {previewJson}
            </pre>
            {!previewError && (
              <div className="flex items-center gap-3 px-5 py-3 text-xs">
                <button type="button" className="eb-btn-ghost" onClick={() => void copyPreview()}>
                  复制预览
                </button>
                <span role="status" style={{ color: 'var(--eb-ink-sub)' }}>
                  {previewCopyNotice}
                </span>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
