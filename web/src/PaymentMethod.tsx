import { useId, useState, type KeyboardEvent } from 'react'
import { ArrowLeftRight, Banknote, Check, ChevronDown } from 'lucide-react'

const options = [
  { value: 'cash', label: 'Наличными', icon: Banknote },
  { value: 'transfer', label: 'Переводом', icon: ArrowLeftRight },
]

export function PaymentMethod() {
  const id = useId()
  const [selected, select] = useState(-1)
  const [active, highlight] = useState(-1)
  const [above, flip] = useState(false)
  const open = active >= 0
  const current = options[selected]
  const Icon = current?.icon

  function show(button: HTMLButtonElement, index = Math.max(0, selected)) {
    const rect = button.getBoundingClientRect()
    flip(window.innerHeight - rect.bottom < 44 * options.length + 24 && rect.top > window.innerHeight - rect.bottom)
    button.focus({ preventScroll: true })
    highlight(index)
  }
  function choose(index: number) {
    select(index)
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
    <div className="payment-choice">
      <label id={id + '-label'} htmlFor={id}>Способ оплаты</label>
      <input type="hidden" name="method" value={current?.value ?? ''} />
      <button type="button" className="method-trigger" role="combobox" id={id}
        aria-labelledby={id + '-label'} aria-required="true" aria-expanded={open}
        aria-controls={open ? id + '-list' : undefined}
        aria-activedescendant={open ? id + '-' + active : undefined}
        onBlur={() => highlight(-1)} onKeyDown={navigate}
        onClick={e => open ? highlight(-1) : show(e.currentTarget)}>
        {Icon && <Icon />}
        <span>{current?.label ?? 'Выберите способ'}</span>
        <ChevronDown />
      </button>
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
  )
}
