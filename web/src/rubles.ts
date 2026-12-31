import { tr } from './terms'
export function formatRubles(value: string) {
  const compact = value.replace(/\s/g, '')
  const parts = /^(\d+)([.,]\d*)?$/.exec(compact)
  if (!parts) return value
  const whole = parts[1]!.replace(/^0+(?=\d)/, '')
  return whole.replace(/\B(?=(\d{3})+(?!\d))/g, ' ') + (parts[2] ?? '')
}

export function acceptsAmount(input: HTMLInputElement, text: string) {
  const start = input.selectionStart ?? input.value.length
  const end = input.selectionEnd ?? start
  const next = input.value.slice(0, start) + text + input.value.slice(end)
  return /^\d+(?:[.,]\d{0,2})?$/.test(next.replace(/\s/g, ''))
}

export function editRubles(input: HTMLInputElement, previous: string) {
  const raw = input.value
  if (raw && !/^\d+(?:[.,]\d{0,2})?$/.test(raw.replace(/\s/g, ''))) {
    input.value = previous
    return
  }
  const formatted = formatRubles(raw)
  if (raw === formatted) return
  // Count significant characters to the right, independent of grouping spaces.
  const end = input.selectionStart ?? raw.length
  let remaining = raw.slice(end).replace(/\s/g, '').length
  let caret = formatted.length
  while (caret > 0 && remaining > 0) {
    if (formatted[--caret] !== ' ') remaining--
  }
  input.value = formatted
  input.setSelectionRange(caret, caret)
}

export function rubles(value: string) {
  const [whole, fraction = ''] = value.replace(/\s/g, '').split(/[.,]/)
  if (!whole || !/^\d+([,.]\d{1,2})?$/.test(value.replace(/\s/g, '')))
    throw Error(tr('money.invalid'))
  return Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
}
