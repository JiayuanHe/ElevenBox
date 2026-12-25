export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let idx = 0
  let val = bytes
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return `${val >= 100 ? val.toFixed(0) : val >= 10 ? val.toFixed(1) : val.toFixed(2)} ${units[idx]}`
}

export function formatSpeed(bytesPerSec: number): string {
  return `${formatBytes(bytesPerSec)}/s`
}

export function formatDuration(seconds: number): string {
  if (!seconds || seconds <= 0) return '00:00:00'
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = Math.floor(seconds % 60)
  return [h, m, s].map((v) => String(v).padStart(2, '0')).join(':')
}

const REGION_PATTERNS: [RegExp, string][] = [
  [/香港|\bHK\b|Hong\s*Kong|🇭🇰/i, 'HK'],
  [/台湾|台北|\bTW\b|Taiwan|🇹🇼/i, 'TW'],
  [/日本|东京|大阪|\bJP\b|Japan|Tokyo|Osaka|🇯🇵/i, 'JP'],
  [/新加坡|狮城|\bSG\b|Singapore|🇸🇬/i, 'SG'],
  [/美国|洛杉矶|硅谷|西雅图|纽约|圣何塞|\bUS\b|USA|United\s*States|🇺🇸/i, 'US'],
  [/韩国|首尔|\bKR\b|Korea|Seoul|🇰🇷/i, 'KR'],
  [/英国|伦敦|\bUK\b|\bGB\b|United\s*Kingdom|London|🇬🇧/i, 'UK'],
  [/德国|法兰克福|\bDE\b|Germany|Frankfurt|🇩🇪/i, 'DE'],
  [/法国|巴黎|\bFR\b|France|Paris|🇫🇷/i, 'FR'],
  [/荷兰|阿姆斯特丹|\bNL\b|Netherlands|🇳🇱/i, 'NL'],
  [/加拿大|温哥华|多伦多|\bCA\b|Canada|🇨🇦/i, 'CA'],
  [/澳大利亚|悉尼|\bAU\b|Australia|🇦🇺/i, 'AU'],
]

export function pickBestNodeId(
  nodes: { id: string; latencyMs: number; speedBps: number }[],
): string {
  let bestID = ''
  let bestScore = -1
  for (const node of nodes) {
    if (node.latencyMs <= 0) continue
    let score = 10000 / (node.latencyMs + 10)
    if (node.speedBps > 0) {
      const mbps = node.speedBps / (1024 * 1024)
      score += 1000 + mbps * 120
    }
    if (score > bestScore) {
      bestScore = score
      bestID = node.id
    }
  }
  return bestID
}

export function nodeRegionCode(name?: string, protocol?: string): string {
  const n = name || ''
  for (const [pattern, code] of REGION_PATTERNS) {
    if (pattern.test(n)) return code
  }
  const p = (protocol || '').replace(/[^a-z0-9]/gi, '').toUpperCase()
  return p.slice(0, 2) || 'ND'
}
