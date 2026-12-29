import { useMemo, useState } from 'react'
import { ChevronDown, Plus, Trash2 } from 'lucide-react'
import type { NodeItem, RoutingConfig, ServicePreset, ServiceRouteRule } from '../types'

interface Props {
  routing: RoutingConfig
  nodes: NodeItem[]
  selectedNodeName: string
  presets: ServicePreset[]
  onUpdateRouting: (mutate: (current: RoutingConfig) => RoutingConfig) => Promise<boolean>
  onSetServiceRouteNode: (serviceId: string, nodeId: string) => Promise<boolean>
}

function routesOf(routing: RoutingConfig): ServiceRouteRule[] {
  return Array.isArray(routing.serviceRoutes) ? routing.serviceRoutes : []
}

export function ServiceRoutesCard({
  routing,
  nodes,
  selectedNodeName,
  presets,
  onUpdateRouting,
  onSetServiceRouteNode,
}: Props) {
  const routes = routesOf(routing)
  const enabledCount = routes.filter((route) => route.enabled).length
  const added = new Set(routes.map((route) => route.serviceId))
  const unused = presets.filter((preset) => !added.has(preset.id))
  const [expanded, setExpanded] = useState<string | null>(null)
  const paused = routing.mode === 'direct' && routes.length > 0

  const presetById = useMemo(() => {
    const map = new Map<string, ServicePreset>()
    for (const preset of presets) map.set(preset.id, preset)
    return map
  }, [presets])

  const addRoute = (serviceId: string) => {
    void onUpdateRouting((current) => ({
      ...current,
      serviceRoutes: [
        ...routesOf(current),
        { serviceId, nodeId: '', enabled: true },
      ],
    }))
  }

  const removeRoute = (serviceId: string) => {
    void onUpdateRouting((current) => ({
      ...current,
      serviceRoutes: routesOf(current).filter((route) => route.serviceId !== serviceId),
    }))
  }

  const toggleRoute = (serviceId: string) => {
    void onUpdateRouting((current) => ({
      ...current,
      serviceRoutes: routesOf(current).map((route) =>
        route.serviceId === serviceId ? { ...route, enabled: !route.enabled } : route,
      ),
    }))
  }

  return (
    <section className="eb-card eb-scene-card space-y-3" aria-label="应用 / 服务专属线路">
      <div className="eb-scene-head">
        <div className="eb-scene-head-left">
          <h2 className="eb-scene-title">应用 / 服务专属线路</h2>
          <span className="eb-scene-pill">{enabledCount} 条生效</span>
        </div>
        <span className="eb-scene-pill eb-scene-default" title={`默认主节点 ${selectedNodeName}`}>
          默认主节点 {selectedNodeName}
        </span>
      </div>
      <p className="eb-scene-sub">为指定服务单独分配出口节点，其余走默认节点</p>

      {paused && (
        <div className="eb-scene-pause" role="status">
          当前处于仅直连，专属线路已暂停，切回智能分流或全局代理后恢复。
        </div>
      )}

      {routes.length === 0 ? (
        <p className="eb-scene-empty">还没有专属线路，点下方预设即可添加。</p>
      ) : (
        <div className="eb-scene-list">
          {routes.map((route) => {
            const preset = presetById.get(route.serviceId)
            const bound = nodes.find((node) => node.id === route.nodeId)
            const offline = Boolean(route.nodeId) && !bound
            const open = expanded === route.serviceId
            return (
              <div key={route.serviceId} className="eb-scene-row">
                <div className="eb-scene-row-main">
                  <span className="eb-scene-badge" aria-hidden="true">
                    {preset?.badge || route.serviceId.slice(0, 2).toUpperCase()}
                  </span>
                  <div className="eb-scene-meta">
                    <div className="eb-scene-name">{preset?.name || route.serviceId}</div>
                    <button
                      type="button"
                      className="eb-link-clean eb-scene-domains-toggle"
                      aria-expanded={open}
                      onClick={() => setExpanded(open ? null : route.serviceId)}
                    >
                      {preset ? `${preset.domains.length} 个域名` : '查看域名'}
                      <ChevronDown className={`h-3 w-3 transition ${open ? 'rotate-180' : ''}`} />
                    </button>
                  </div>
                  <label className="eb-scene-node">
                    <select
                      aria-label={`${preset?.name || route.serviceId} 出口节点`}
                      className="eb-sel"
                      value={bound ? route.nodeId : ''}
                      onChange={(e) => void onSetServiceRouteNode(route.serviceId, e.target.value)}
                    >
                      <option value="">跟随默认主节点</option>
                      {nodes.map((node) => (
                        <option key={node.id} value={node.id}>
                          {node.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  <input
                    type="checkbox"
                    className="eb-switch-input"
                    aria-label={`启用 ${preset?.name || route.serviceId}`}
                    checked={route.enabled}
                    onChange={() => toggleRoute(route.serviceId)}
                  />
                  <button
                    type="button"
                    className="eb-scene-remove"
                    aria-label={`移除 ${preset?.name || route.serviceId}`}
                    onClick={() => removeRoute(route.serviceId)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
                {open && preset && (
                  <div className="eb-scene-domains">
                    {preset.domains.map((domain) => (
                      <span key={domain} className="eb-scene-domain">
                        .{domain}
                      </span>
                    ))}
                  </div>
                )}
                {offline && (
                  <p className="eb-scene-fallback">
                    原绑定节点「{route.nodeName || route.nodeId}」已下线，已自动回退至默认节点
                  </p>
                )}
              </div>
            )
          })}
        </div>
      )}

      {unused.length > 0 && (
        <div className="eb-scene-quick">
          {unused.map((preset) => (
            <button
              key={preset.id}
              type="button"
              className="eb-scene-chip"
              onClick={() => addRoute(preset.id)}
            >
              <Plus className="h-3 w-3" />
              <span className="eb-scene-badge eb-scene-badge-sm">{preset.badge}</span>
              {preset.name}
            </button>
          ))}
        </div>
      )}
    </section>
  )
}
