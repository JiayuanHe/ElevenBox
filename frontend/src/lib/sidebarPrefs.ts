const hideNormalKey = 'elevenbox.sidebar.hideNormal'
const listeners = new Set<() => void>()
let hiddenCache: boolean | null = null

export function readHideNormalStatus(): boolean {
  if (hiddenCache !== null) return hiddenCache
  try {
    hiddenCache = localStorage.getItem(hideNormalKey) === 'true'
  } catch {
    hiddenCache = false
  }
  return hiddenCache
}

export function writeHideNormalStatus(hidden: boolean) {
  hiddenCache = hidden
  try {
    localStorage.setItem(hideNormalKey, String(hidden))
  } catch {
    /* Storage may be disabled. Keep the in-memory preference. */
  }
  listeners.forEach((listener) => listener())
}

export function subscribeHideNormalStatus(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}
