import { test } from 'node:test'
import assert from 'node:assert/strict'
import { calculate } from './ui/index.js'

const base = { price: '100000', months: '12', initial: '20000', rate: '15', step: '50', unit: '%', date: '2027-01-31' }
const calc = overrides => calculate({ ...base, ...overrides })

test('total, payment and overpayment use upward rounding', () => {
  assert.deepEqual(calc({}), { total: 115000, debt: 95000, payment: 7950, extra: 15000, advance: 20000, last: 'декабрь 2027 г.' })
  assert.equal(calc({ rate: '10,01' }).extra, 10050)
  assert.equal(calc({ rate: '10' }).extra, 10000)
})
test('apply markup once to full price even with legacy mode values', () => {
  assert.deepEqual(calc({ mode: 'balance', initial: '', percent: '20', byPercent: true }), calc({}))
  assert.equal(calc({ mode: 'monthly', rate: '1,25' }).extra, 1250)
  assert.equal(calc({ unit: '₽', rate: '1250' }).extra, 1250)
  assert.match(calc({ months: '2' }).last, /^февраль/)
})
test('invalid input cannot be exported', () => {
  for (const bad of [{ months: '' }, { step: '0' }, { initial: '100001' }, { price: '' }]) {
    assert.equal(calc(bad).total, undefined)
  }
})
