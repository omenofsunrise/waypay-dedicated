import { tr } from './terms'
import { useId, useState, type KeyboardEvent } from 'react'
import { Page } from './Parts'
import type { Contract } from './Sales'
import { useData } from './api'
import { useWorkspace } from './model'
import { ArrowLeftRight, Banknote, Check, ChevronDown, Wallet } from 'lucide-react'

const defaults = () => [
  { value: 'cash', label: tr('payment.method.cash'), icon: Banknote },
  { value: 'transfer', label: tr('payment.method.transfer'), icon: ArrowLeftRight },
]

export function PaymentMethod({ sale }: { sale: Contract }) {
  const id = useId()
  const { revision, plugins } = useWorkspace()
  const enabled = plugins.filter(p => p.plugin.enabled).map(p => p.plugin.sha256).join(',')
  const { data, error } = useData<{items: { value: string; label: string }[]}>('/sales/payment-methods', revision + ':' + enabled)
  const options = data?.items.map(item => ({
    ...item, label: defaults().find(option => option.value === item.value)?.label ?? item.label, icon: defaults().find(option => option.value === item.value)?.icon ?? Wallet,
  })) ?? defaults()
  const [value, select] = useState('')
  const selected = options.findIndex(item => item.value === value)
  const [index, highlight] = useState(-1)
  const active = Math.min(index, options.length - 1)
  const [above, flip] = useState(false)
  const open = active >= 0
  const current = options[selected]
  const Icon = current?.icon

  function show(button: HTMLButtonElement, index = Math.max(0, selected)) {
    const rect = button.getBoundingClientRect()
    flip(window.innerHeight - rect.bottom < 44 * options.length + 24 && rect.top > window.innerHeight - rect.bottom)
    button.focus({ preventScroll: true })
    highlight(index)
    requestAnimationFrame(() => document.getElementById(id + '-' + index)?.scrollIntoView({ block: 'nearest' }))
  }
  function choose(index: number) {
    select(options[index]?.value ?? '')
    highlight(-1)
  }
  function navigate(e: KeyboardEvent<HTMLButtonElement>) {
    const last = options.length - 1
    switch (e.key) {
      case 'ArrowDown':
        show(e.currentTarget, open ? Math.min(last, active + 1) : Math.max(0, selected))
        break
      case 'ArrowUp':
        show(e.currentTarget, open ? Math.max(0, active - 1) : selected < 0 ? last : selected)
        break
      case 'Home': show(e.currentTarget, 0); break
      case 'End': show(e.currentTarget, last); break
      case 'Escape': highlight(-1); break
      case 'Enter':
      case ' ':
        if (open) choose(active)
        else show(e.currentTarget)
        break
      default: return
    }
    e.preventDefault()
  }

  return (
    <>
    <div className="payment-choice">
      <label id={id + '-label'} htmlFor={id}>{tr('payment.method.title')}</label>
      <input type="hidden" name="method" value={current?.value ?? ''} />
      <button type="button" className="method-trigger" role="combobox" id={id}
        aria-labelledby={id + '-label'} aria-required="true" aria-expanded={open}
        aria-controls={open ? id + '-list' : undefined}
        aria-activedescendant={open ? id + '-' + active : undefined}
        onBlur={() => highlight(-1)} onKeyDown={navigate}
        onClick={e => open ? highlight(-1) : show(e.currentTarget)}>
        {Icon && <Icon />}
        <span>{current?.label ?? tr('payment.method.placeholder')}</span>
        <ChevronDown />
      </button>
      {error && <small role="alert">{tr('payment.method.fallback')}</small>}
      {open && (
        <div className={'method-options' + (above ? ' above' : '')} role="listbox"
          id={id + '-list'} aria-labelledby={id + '-label'} onMouseDown={e => e.preventDefault()}>
          {options.map(({ value, label, icon: Symbol }, index) => (
            <div key={value} role="option" id={id + '-' + index} aria-selected={selected === index}
              className={index === active ? 'highlighted' : ''}
              onMouseMove={() => highlight(index)} onClick={() => choose(index)}>
              <Symbol />{label}{selected === index && <Check />}
            </div>
          ))}
        </div>
      )}
    </div>
    {current?.value.includes(':') && (
      <Page route={'payment.method.' + current.value.replace(':', '.')} data={sale} />
    )}
    </>
  )
}
