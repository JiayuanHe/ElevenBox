import type { NodeItem, ServicePreset } from '../types'

function hopLabel(
  hop: string,
  nodes: Array<Pick<NodeItem, 'id' | 'name'>>,
  presets: Array<Pick<ServicePreset, 'id' | 'name'>>,
): string {
  const tag = hop.trim()
  if (!tag) return ''
  if (tag === 'proxy') return '默认节点'
  if (tag === 'direct') return '直连'
  if (tag === 'block' || tag === 'reject') return '拦截'
  if (tag.startsWith('scene-')) {
    const serviceId = tag.slice('scene-'.length)
    const preset = presets.find((item) => item.id === serviceId)
    return preset ? `${preset.name} 专线` : `${serviceId} 专线`
  }
  if (tag.startsWith('node-')) {
    const exact = nodes.find((node) => tag === `node-${node.id}`)
    if (exact?.name) return exact.name
    const stripped = tag.replace(/^node-/, '')
    const byId = nodes.find((node) => node.id === stripped || node.id === tag)
    if (byId?.name) return byId.name
    if (stripped.startsWith('node-')) {
      const nested = nodes.find((node) => node.id === stripped)
      if (nested?.name) return nested.name
    }
    return stripped.startsWith('node-') ? stripped.replace(/^node-/, '') : stripped
  }
  return tag.replace(/node-node-/g, 'node-')
}

export function formatOutboundChain(
  chain: string,
  nodes: Array<Pick<NodeItem, 'id' | 'name'>> = [],
  presets: Array<Pick<ServicePreset, 'id' | 'name'>> = [],
): string {
  if (!chain) return '未知'
  const hops = chain
    .split(/\s*→\s*/)
    .map((item) => item.trim())
    .filter(Boolean)
  if (hops.length === 0) return '未知'

  const scene: string[] = []
  const nodeHops: string[] = []
  const rest: string[] = []
  for (const hop of hops) {
    const label = hopLabel(hop, nodes, presets)
    if (!label) continue
    if (hop.startsWith('scene-')) scene.push(label)
    else if (hop.startsWith('node-')) nodeHops.push(label)
    else rest.push(label)
  }
  const ordered = [...scene, ...nodeHops, ...rest]
  const text = (ordered.length > 0 ? ordered : hops.map((hop) => hopLabel(hop, nodes, presets))).join(' → ')
  return text.replace(/node-node-/g, '')
}

export function isDirectChain(chain: string): boolean {
  return chain === 'direct' || chain.split(/\s*→\s*/).every((hop) => hop.trim() === 'direct')
}
