import type { Contract } from './Sales'

export function scheduleRows(s: Contract, today: string) {
  let remaining = s.paid
  return s.lines.map(line => {
    const covered = line.covered ?? Math.min(remaining, line.amount)
    remaining -= covered
    const days = !s.terminated_at && covered < line.amount && line.due < today
      ? (Date.parse(today) - Date.parse(line.due)) / 86400000 : 0
    return { ...line, covered, days }
  })
}
