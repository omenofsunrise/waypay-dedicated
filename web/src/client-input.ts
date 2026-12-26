export const today = () => new Date().toLocaleDateString('sv-SE')

export const namePattern = String.raw`\p{L}[\p{L}\p{M}]*(?:[ '’\-]\p{L}[\p{L}\p{M}]*)*`

function formatName(value: string) {
  return value
    .replace(/[^\p{L}\p{M} '’‑‐-]/gu, '')
    .replace(/[‑‐]/g, '-')
    .trimStart()
    .replace(/ +/g, ' ')
    .replace(/(?:^|[ '’-])\p{L}/gu, (part) => part.toUpperCase())
}

export function editName(input: HTMLInputElement) {
  const pos = input.selectionStart ?? input.value.length
  const caret = formatName(input.value.slice(0, pos)).length
  input.value = formatName(input.value)
  input.setSelectionRange(caret, caret)
}

export const phonePattern = String.raw`\+7 \(\d{3}\) \d{3}-\d{2}-\d{2}`

export function formatPhone(raw: string, previous = '') {
  const value = raw.trim()
  if (!value) return ''
  if (value === '+') return previous === '+7' ? '' : '+7'
  if (!/^\+?[\d ()-]+$/.test(value)) return previous

  const digits = value.replace(/\D/g, '')
  if (!digits || (value.startsWith('+') && !digits.startsWith('7')))
    return previous
  const prefix =
    value.startsWith('+') || (digits.length !== 10 && /^[78]/.test(digits))
  const local = prefix ? digits.slice(1) : digits
  if (local.length > 10) return previous
  let result = '+7'
  if (local) result += ' (' + local.slice(0, 3)
  if (local.length >= 3) result += ')'
  if (local.length > 3) result += ' ' + local.slice(3, 6)
  if (local.length > 6) result += '-' + local.slice(6, 8)
  if (local.length > 8) result += '-' + local.slice(8)
  return result
}

export function editPhone(input: HTMLInputElement, previous: string) {
  const raw = input.value
  const pos = input.selectionStart ?? raw.length
  const formatted = formatPhone(raw, previous)
  // Keep the same number of digits to the right when editing the middle.
  let remaining = raw.slice(pos).replace(/\D/g, '').length
  let caret = formatted.length
  while (remaining && caret > 0) {
    if (/\d/.test(formatted.charAt(--caret))) remaining--
  }
  if (formatted === previous && raw.length < previous.length) {
    // Backspace over a separator should move past it.
    caret = pos
  }
  input.value = formatted
  input.setSelectionRange(caret, caret)
  return formatted
}
