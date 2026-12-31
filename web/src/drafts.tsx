import { tr } from './terms'
import { Ui } from './Parts'
import { displayDate, validateDate } from './date-input'
import { RotateCcw } from 'lucide-react'
import { useEffect, useLayoutEffect, useReducer, useRef, useState } from 'react'
import { formatRubles } from './rubles'
import { instance } from './api'
import { useWorkspace } from './model'

type Snapshot<T> = { fields: Record<string, string>; extra: T }

export function useDraft<T>(scope: string | null, valid: (value: T) => boolean) {
  const { user } = useWorkspace()
  const key = scope && JSON.stringify(['waypay.draft.v1', instance, user.user_id, scope])
  const [initial] = useState(() => {
    try {
      const raw = key && localStorage.getItem(key)
      if (!raw) return {}
      const data: Snapshot<T> = JSON.parse(raw)
      if (data.fields && Object.values(data.fields).every(v => typeof v === 'string') &&
          valid(data.extra)) return { data }
      return { invalid: true }
    } catch {
      return { invalid: true }
    }
  })
  return { key, initial }
}

export function useDraftForm<T>(
  storage: ReturnType<typeof useDraft<T>>,
  extra: T,
  reset: () => void,
  busy: boolean,
  notifyRestore = true,
) {
  const { key, initial } = storage
  const form = useRef<HTMLFormElement>(null)
  const previous = useRef<string | undefined>(undefined)
  const cleared = useRef(false)
  // Plugins may arrive after the initial form render or remount after a settings change.
  const extras = useRef(Object.fromEntries(
    Object.entries(initial.data?.fields ?? {}).filter(([name]) => name.startsWith('wp:')),
  ))
  const restored = useRef(new WeakSet<HTMLInputElement>())
  const [status, setStatus] = useState(initial.invalid ? 'error' : initial.data ? 'restored' : 'empty')
  useEffect(() => {
    if (status !== 'restored') return
    const timer = window.setTimeout(() => setStatus('saved'), 2000)
    return () => window.clearTimeout(timer)
  }, [status])
  const [, changed] = useReducer(n => n + 1, 0)
  useLayoutEffect(() => {
    if (!key || !form.current || cleared.current) return
    const fields: Record<string, string> = { ...extras.current }
    // Include disabled fields during preview and submission.
    for (const input of form.current.querySelectorAll('input[name]')) {
      if (!(input instanceof HTMLInputElement) || input.hasAttribute('data-price') || input.closest('[data-private]') || input.name.startsWith('doc:')) continue
      if (input.name.startsWith('wp:')) {
        const saved = extras.current[input.name]
        if (!restored.current.has(input) && saved !== undefined) input.value = saved
        restored.current.add(input)
        fields[input.name] = extras.current[input.name] = input.value
        continue
      }
      const value = initial.data?.fields[input.name]
      if (previous.current === undefined && typeof value === 'string') {
        if (input.hasAttribute('data-calendar')) {
          input.value = displayDate(value)
          validateDate(input)
        } else input.value = input.inputMode === 'decimal' ? formatRubles(value) : value
      }
      fields[input.name] = input.value
    }
    const next = JSON.stringify({ fields, extra })
    const before = previous.current
    previous.current = next
    if (!before || next === before) return
    try {
      localStorage.setItem(key, next)
      queueMicrotask(() => setStatus('saved'))
    } catch {
      queueMicrotask(() => setStatus('error'))
    }
  })

  function clear() {
    try {
      if (key) localStorage.removeItem(key)
      cleared.current = true
      return true
    } catch {
      setStatus('error')
      return false
    }
  }

  function discard() {
    if (window.confirm(tr('draft.confirm')) && clear()) reset()
  }

  return {
    clear,
    formProps: {
      ref: form,
      // Rendering before a select's change event restores its previous value.
      // Controlled selects already update the draft through their own state.
      onInput: (event: React.FormEvent<HTMLFormElement>) => {
        if (event.target instanceof HTMLInputElement) changed()
      },
      onBlur: () => changed(),
    },
    notice: (
      <div className="line draft-notice">
        {notifyRestore && status === 'restored' && (
          <div className="draft-toast" role="status">{tr('draft.restored')}</div>
        )}
        {status === 'error' && (
          <small role="alert">
            {tr('draft.error')}
          </small>
        )}
        <Ui id="draft.clear">
          <button type="button" disabled={busy || status === 'empty'} onClick={discard}
            aria-label={tr('draft.clear')} title={tr('draft.clear')}>
            <RotateCcw size={16} />
            <span>{tr('draft.clear')}</span>
          </button>
        </Ui>
      </div>
    ),
  }
}
