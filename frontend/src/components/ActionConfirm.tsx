import { useEffect, useRef, useState } from 'react'

type Prompt = {
  title: string
  message: string
  action: string
  danger?: boolean
}

// WKWebView can silently cancel window.confirm when the host has no JS dialog delegate.
export function useActionConfirm() {
  const [prompt, setPrompt] = useState<Prompt | null>(null)
  const pending = useRef<((confirmed: boolean) => void) | null>(null)
  const dialog = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    if (!prompt || !dialog.current) return
    const el = dialog.current
    if (el.showModal) el.showModal()
    else el.setAttribute('open', '')
    el.querySelector('button')?.focus()
    return () => el.close?.()
  }, [prompt])

  const ask = (options: Prompt) => new Promise<boolean>(resolve => {
    if (pending.current) return resolve(false)
    pending.current = resolve
    setPrompt(options)
  })

  const finish = (answer: boolean) => {
    const resolve = pending.current
    pending.current = null
    setPrompt(null)
    resolve?.(answer)
  }

  const confirmation = prompt && (
    <dialog ref={dialog} role="alertdialog" aria-labelledby="confirm-title" aria-describedby="confirm-detail"
      onCancel={event => { event.preventDefault(); finish(false) }}
      className="fixed inset-0 z-[110] m-auto w-full max-w-sm rounded-2xl border p-5 shadow-2xl backdrop:bg-black/45"
      style={{ background: 'var(--eb-surface)', color: 'var(--eb-ink)', borderColor: 'var(--eb-border-strong)' }}>
      <h2 id="confirm-title" className="text-sm font-bold">{prompt.title}</h2>
      <p id="confirm-detail" className="mt-2 max-h-48 overflow-auto break-all text-xs leading-relaxed"
        style={{ color: 'var(--eb-ink-sub)' }}>{prompt.message}</p>
      <div className="mt-5 flex justify-end gap-2">
        <button type="button" data-dismiss className="eb-btn-ghost" onClick={() => finish(false)}>取消</button>
        <button type="button" className={prompt.danger ? 'eb-btn-danger' : 'eb-btn-solid'}
          onClick={() => finish(true)}>{prompt.action}</button>
      </div>
    </dialog>
  )

  return { ask, confirmation }
}
