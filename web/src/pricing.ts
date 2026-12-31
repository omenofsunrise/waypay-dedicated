import { formatRubles } from './rubles'

export type Unit = 'percent' | 'amount'
export type Price = {
  buy: string
  quantity: string
  source: Unit | 'sell'
  value: string
}

export const emptyPrice: Price = { buy: '', quantity: '1', source: 'sell', value: '' }

// Money is in kopecks, percentages in hundredths of a percent.
function hundredths(raw: string) {
  const match = /^(-?)(\d{1,16})(?:[.,](\d{0,2}))?$/.exec(raw.replace(/\s/g, ''))
  if (!match) return null
  return BigInt(match[1]! + match[2]! + (match[3] ?? '').padEnd(2, '0'))
}

function rounded(value: bigint, divisor: bigint) {
  const sign = value < 0n ? -1n : 1n
  return sign * ((sign * value + divisor / 2n) / divisor)
}

function display(value: bigint | null) {
  if (value === null) return ''
  const digits = (value < 0n ? -value : value).toString().padStart(3, '0')
  const fraction = digits.slice(-2).replace(/^00$/, '')
  return (value < 0n ? '-' : '') + formatRubles(digits.slice(0, -2)) +
    (fraction ? ',' + fraction : '')
}

export function calculatePrice(price: Price, unit: Unit) {
  const buy = hundredths(price.buy)
  const value = hundredths(price.value)
  let sell = price.source === 'sell' ? value : null
  let markup: bigint | null = null
  if (buy !== null && buy > 0n && value !== null) {
    if (price.source === 'amount') sell = buy + value
    if (price.source === 'percent') sell = buy + rounded(buy * value, 10000n)
    if (sell !== null) {
      markup = unit === 'amount' ? sell - buy : rounded((sell - buy) * 10000n, buy)
    }
  }
  const count = Number(price.quantity)
  return {
    sell: price.source === 'sell' ? price.value : display(sell),
    markup: price.source === unit ? price.value : display(markup),
    total: sell !== null && sell > 0n && Number.isInteger(count) && count > 0
      ? Number(sell) * count : 0,
  }
}

export type Deposit = { source: Unit; value: string }

export function calculateDeposit(total: number, deposit: Deposit) {
  const base = Number.isSafeInteger(total) && total > 0 ? BigInt(total) : 0n
  const value = hundredths(deposit.value)
  if (value === null) return { amount: '', percent: '' }
  if (deposit.source === 'percent') {
    return {
      amount: display(rounded(base * value, 10000n)),
      percent: deposit.value,
    }
  }
  return {
    amount: deposit.value,
    percent: base ? display(rounded(value * 10000n, base)) : '',
  }
}

// The standard schedule allocates the remaining kopecks to the first months.
export function monthlyPayment(total: number, advance: string, months: number) {
  const deposit = hundredths(advance || '0')
  if (!Number.isSafeInteger(total) || total < 1 || total > 999999999999 ||
      !Number.isInteger(months) || months < 1 || months > 120 ||
      deposit === null || deposit < 0n || deposit > BigInt(total - months)) return null
  return Math.ceil((total - Number(deposit)) / months)
}
