import { tr } from './terms'
import { Ui } from './Parts'
import { useId, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { CalendarDays, ChevronLeft, ChevronRight } from 'lucide-react'
import { displayDate, isoDate, maskDate, validateDate } from './date-input'
import './calendar.css'

const months = () => [tr('calendar.january'), tr('calendar.february'), tr('calendar.march'), tr('calendar.april'), tr('calendar.may'), tr('calendar.june'),
  tr('calendar.july'), tr('calendar.august'), tr('calendar.september'), tr('calendar.october'), tr('calendar.november'), tr('calendar.december')]
const pad = (n: number) => String(n).padStart(2, '0')
const localDay = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })

type Props = {
  name: string
  defaultValue?: string
  min?: string
  max?: string
  required?: boolean
  disabled?: boolean
  onDate?: (iso: string) => void
}

export function DateInput({
  name, defaultValue = '', min = '0001-01-01', max = '9999-12-31', required, disabled, onDate,
}: Props) {
  const input = useRef<HTMLInputElement>(null)
  const popup = useRef<HTMLDialogElement>(null)
  const id = useId()
  const [view, setView] = useState('')
  const [selected, select] = useState('')
  const today = localDay()
  const month = view || today.slice(0, 7)
  const year = Number(month.slice(0, 4))
  const index = Number(month.slice(5)) - 1
  const offset = (new Date(month + '-01').getUTCDay() + 6) % 7
  const end = new Date(month + '-01')
  end.setUTCMonth(index + 1, 0)
  const days = end.getUTCDate()
  const first = min.slice(0, 7)
  const last = max.slice(0, 7)
  const allowed = (date: string) => date >= min && date <= max

  useLayoutEffect(() => {
    const field = input.current!
    validateDate(field)
    const form = field.form
    // Keep the API contract while the editable value uses Russian notation.
    function serialize(event: FormDataEvent) {
      if (event.formData.has(name)) event.formData.set(name, isoDate(field.value))
    }
    form?.addEventListener('formdata', serialize)
    return () => form?.removeEventListener('formdata', serialize)
  }, [name, min, max])

  useLayoutEffect(() => {
    if (!view) return
    const dialog = popup.current!
    const field = input.current!
    if (!dialog.open) {
      dialog.showModal()
      // Safari otherwise focuses the first enabled month control.
      dialog.focus({ preventScroll: true })
    }
    function position() {
      const rect = field.getBoundingClientRect()
      const { offsetWidth: w, offsetHeight: h } = dialog
      const top = rect.bottom + h + 18 <= innerHeight ? rect.bottom + 6 : rect.top - h - 6
      dialog.style.left = Math.max(12, Math.min(rect.left, innerWidth - w - 12)) + 'px'
      dialog.style.top = (top < 12 ? Math.max(12, (innerHeight - h) / 2) : top) + 'px'
    }
    position()
    window.addEventListener('resize', position)
    return () => window.removeEventListener('resize', position)
  }, [view])

  function open() {
    const date = isoDate(input.current!.value)
    select(date)
    const start = date || today
    setView((start < min ? min : start > max ? max : start).slice(0, 7))
  }
  function choose(date: string) {
    const field = input.current!
    field.value = displayDate(date)
    validateDate(field)
    onDate?.(date)
    popup.current!.close()
    field.dispatchEvent(new Event('input', { bubbles: true }))
    field.focus()
  }
  function move(delta: number) {
    const n = index + delta
    setView(String(year + Math.floor(n / 12)).padStart(4, '0') + '-' + pad((n + 12) % 12 + 1))
  }
  const startYear = Math.max(Number(min.slice(0, 4)), Math.min(year - 80, 1900))
  const endYear = Math.min(Number(max.slice(0, 4)), Math.max(year + 20, Number(today.slice(0, 4)) + 15))

  return (
    <span className="date-field">
      <input ref={input} name={name} data-calendar="" inputMode="numeric"
        placeholder={tr('calendar.placeholder')} autoComplete="off" required={required} disabled={disabled}
        min={min} max={max} defaultValue={displayDate(defaultValue)}
        onKeyDown={e => {
          const field = e.currentTarget
          const pos = field.selectionStart
          if (pos !== null && pos === field.selectionEnd) {
            if (e.key === 'Backspace' && field.value[pos - 1] === '.')
              field.setSelectionRange(pos - 1, pos - 1)
            if (e.key === 'Delete' && field.value[pos] === '.')
              field.setSelectionRange(pos + 1, pos + 1)
          }
          if (e.key === 'ArrowDown') {
            e.preventDefault()
            open()
          }
        }}
        onChange={e => {
          maskDate(e.currentTarget)
          const iso = validateDate(e.currentTarget)
          onDate?.(iso)
        }}
      />
      <Ui id="calendar.open" data={name}>
        <button type="button" disabled={disabled} aria-label={tr('calendar.open')} aria-haspopup="dialog"
          aria-expanded={!!view} aria-controls={view ? id : undefined} onClick={open}>
          <CalendarDays size={19} />
        </button>
      </Ui>
      {view && createPortal(
        <dialog className="date-popup" ref={popup} id={id} aria-label={tr('calendar.title')}
          // Portal events bubble through React to the draft form. A render between
          // input and change resets the controlled month and year selects.
          onInput={e => e.stopPropagation()}
          onClose={() => setView('')}
          onClick={e => {
            if (e.target === e.currentTarget) popup.current?.close()
          }}>
          <div className="calendar-body">
            <div className="calendar-head">
              <Ui id="calendar.previous">
                <button type="button" aria-label={tr('calendar.previous')} disabled={month <= first}
                  onClick={() => move(-1)}><ChevronLeft /></button>
              </Ui>
              <Ui id="calendar.month">
                <select aria-label={tr('calendar.month')} value={month.slice(5)}
                  onChange={e => setView(month.slice(0, 5) + e.target.value)}>
                  {months().map((label, i) => {
                    const value = pad(i + 1)
                    const target = month.slice(0, 5) + value
                    return <option key={value} value={value} disabled={target < first || target > last}>{label}</option>
                  })}
                </select>
              </Ui>
              <Ui id="calendar.year">
                <select aria-label={tr('calendar.year')} value={year} onChange={e => {
                  const target = e.target.value.padStart(4, '0') + month.slice(4)
                  setView(target < first ? first : target > last ? last : target)
                }}>
                  {Array.from({ length: endYear - startYear + 1 }, (_, i) =>
                    <option key={i}>{endYear - i}</option>)}
                </select>
              </Ui>
              <Ui id="calendar.next">
                <button type="button" aria-label={tr('calendar.next')} disabled={month >= last}
                  onClick={() => move(1)}><ChevronRight /></button>
              </Ui>
            </div>
            <div className="calendar-days">
              {[tr('calendar.mon'),tr('calendar.tue'),tr('calendar.wed'),tr('calendar.thu'),tr('calendar.fri'),tr('calendar.sat'),tr('calendar.sun')].map((d, index) => <span key={index}>{d}</span>)}
              {Array.from({ length: days }, (_, i) => {
                const date = month + '-' + pad(i + 1)
                return <Ui key={date} id="calendar.day" data={date}><button type="button" disabled={!allowed(date)}
                  style={i === 0 ? { gridColumnStart: offset + 1 } : undefined}
                  aria-label={displayDate(date)} aria-pressed={selected === date}
                  aria-current={date === today ? 'date' : undefined}
                  onClick={() => choose(date)}>{i + 1}</button></Ui>
              })}
            </div>
            <div className="calendar-foot">
              <Ui id="calendar.clear"><button type="button" onClick={() => choose('')}>{tr('calendar.clear')}</button></Ui>
              <Ui id="calendar.today"><button type="button" disabled={!allowed(today)} onClick={() => choose(today)}>{tr('calendar.today')}</button></Ui>
            </div>
          </div>
        </dialog>, document.body,
      )}
    </span>
  )
}
