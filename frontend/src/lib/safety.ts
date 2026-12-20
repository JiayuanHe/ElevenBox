import type { AppSettings, RuntimeStatus } from '../types'

export function networkPatch(mixed: string, api: string, path: string) {
  if (![mixed, api].every(v => /^\d+$/.test(v) && +v >= 1 && +v <= 65535)) {
    throw new Error('端口必须是 1 到 65535 的整数')
  }
  if (+mixed === +api) throw new Error('混合代理和监控端口不能相同')
  const corePath = path.trim()
  if (corePath && (!/^(?:[a-z]:[\\/]|\/|\\\\)/i.test(corePath) || /[\r\n\0]|[\\/]$/.test(corePath))) {
    throw new Error('请输入内核文件的完整路径，或留空使用默认内核')
  }
  return { mixedPort: +mixed, clashApiPort: +api, corePath }
}

export function lanAddress(ip: string, settings: AppSettings, status: RuntimeStatus) {
  const port = status.activeMixedPort
  if (!settings.allowLan || !status.connected || status.connecting || !port ||
      !Number.isInteger(port) || port < 1 || port > 65535) return ''
  const parts = ip.split('.')
  if (parts.length !== 4 || parts.some(v => !/^\d{1,3}$/.test(v) || +v > 255) ||
      ['0', '127'].includes(parts[0])) return ''
  return ip + ':' + port
}

export function validCIDR(input: string) {
  const match = /^([^/]+)\/(\d{1,3})$/.exec(input)
  if (!match) return false
  const [, address, prefix] = match
  if (address.includes(':')) {
    if (!/^[0-9a-f:.]+$/i.test(address) || +prefix > 128) return false
    try {
      new URL('http://[' + address + ']/')
      return true
    } catch {
      return false
    }
  }
  const parts = address.split('.')
  return +prefix <= 32 && parts.length === 4 &&
    parts.every(v => /^(0|[1-9]\d{0,2})$/.test(v) && +v <= 255)
}

export function safePreview(raw: string) {
  // Old desktop builds include credentials for every outbound. Never fall back to raw text.
  let config
  try {
    config = JSON.parse(raw)
  } catch {
    throw new Error('配置格式异常，无法安全显示预览')
  }
  if (!config || typeof config !== 'object') throw new Error('无效的配置预览')
  return JSON.stringify(config, (key, value) =>
    /password|uuid|secret|token|(?:private|public|pre[_-]?shared|api|access)[_-]?key|authorization|headers|path$|^short[_-]?id$|^username$/i.test(key)
      ? '••••••' : typeof value === 'string' ? displayError(value) : value, 2)
}

export function displayError(error: unknown) {
  return (error instanceof Error ? error.message : String(error))
    .replace(/[a-z][\w+.-]*:\/\/[^\s"'<>]+/gi, '[链接已隐藏]')
}

export async function copyText(value: string) {
  try {
    await navigator.clipboard.writeText(value)
  } catch {
    const field = document.createElement('textarea')
    field.value = value
    field.style.cssText = 'position:fixed;opacity:0'
    const previous = document.activeElement
    document.body.appendChild(field)
    try {
      field.select()
      if (!document.execCommand('copy')) throw new Error('复制失败')
    } finally {
      field.remove()
      if (previous instanceof HTMLElement) previous.focus()
    }
  }
}

// Queue changes, not full snapshots. Each writer reads current settings/rules after its predecessor.
export function serialQueue() {
  let tail = Promise.resolve()
  return <T,>(action: () => Promise<T>) => {
    const result = tail.then(action)
    tail = result.then(() => undefined, () => undefined)
    return result
  }
}
