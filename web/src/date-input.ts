import { tr } from './terms'
export function displayDate(value: string) {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) ? value.split('-').reverse().join('.') : value
}

export function isoDate(value: string) {
  if (!/^\d{2}\.\d{2}\.\d{4}$/.test(value)) return ''
  const iso = value.split('.').reverse().join('-')
  const date = new Date(iso)
  return Number.isFinite(date.getTime()) && date.toISOString().startsWith(iso) ? iso : ''
}

export function validateDate(input: HTMLInputElement) {
  const iso = isoDate(input.value)
  let error = ''
  if (input.value && !iso) error = tr('calendar.invalid')
  else if (iso && iso < input.min) error = (tr('calendar.min') + " ") + displayDate(input.min)
  else if (input.max && iso > input.max) error = (tr('calendar.max') + " ") + displayDate(input.max)
  input.setCustomValidity(error)
  return error ? '' : iso
}

export function maskDate(input: HTMLInputElement) {
  const raw = displayDate(input.value)
  const digits = raw.replace(/\D/g, '').slice(0, 8)
  const pos = input.selectionStart ?? raw.length
  const count = raw.slice(0, pos).replace(/\D/g, '').length
  input.value = [digits.slice(0, 2), digits.slice(2, 4), digits.slice(4)].filter(Boolean).join('.')
  const caret = count + Number(count > 2) + Number(count > 4)
  input.setSelectionRange(caret, caret)
}
