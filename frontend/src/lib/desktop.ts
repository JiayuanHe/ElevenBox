import { useEffect, useState } from 'react'

export function useForeground() {
  const [visible, setVisible] = useState(document.visibilityState !== 'hidden')
  useEffect(() => {
    let nativeVisible = true
    const pauses = new Set<string>()
    const sync = () => setVisible(nativeVisible && document.visibilityState !== 'hidden' && pauses.size === 0)
    const visibility = window.runtime?.EventsOn<boolean>('system:visibility', value => {
      nativeVisible = value
      sync()
    })
    const power = window.runtime?.EventsOn<{state: string}>('system:power', ({state}) => {
      if (state === 'locked' || state === 'suspended') pauses.add(state)
      if (state === 'unlocked') pauses.delete('locked')
      if (state === 'resumed') pauses.delete('suspended')
      sync()
    })
    document.addEventListener('visibilitychange', sync)
    sync()
    return () => {
      visibility?.()
      power?.()
      document.removeEventListener('visibilitychange', sync)
    }
  }, [])
  return visible
}

export function useEscape() {
  useEffect(() => {
    function escape(event: KeyboardEvent) {
      if (event.key !== 'Escape' || event.isComposing || event.repeat || event.defaultPrevented) return
      const layers = [...document.querySelectorAll<HTMLElement>('main .fixed')].filter(el => el.querySelector('[data-dismiss]'))
      const top = layers.sort((a, b) => (parseInt(getComputedStyle(a).zIndex) || 0) - (parseInt(getComputedStyle(b).zIndex) || 0)).at(-1)
      const input = document.activeElement
      if (input instanceof HTMLInputElement && input.placeholder.includes('搜索') && (!top || top.contains(input))) {
        if (input.value) {
          Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, '')
          input.dispatchEvent(new Event('input', { bubbles: true }))
        } else input.blur()
      } else if (top) top.querySelector<HTMLElement>('[data-dismiss]')?.click()
      else return
      event.preventDefault()
      event.stopPropagation()
    }
    window.addEventListener('keydown', escape, true)
    return () => window.removeEventListener('keydown', escape, true)
  }, [])
}
