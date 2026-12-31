import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { activate } from '../../examples/professional/ui/index.js'

test('professional terminology is scoped and reversible', async () => {
  const server = await createServer({
    root: fileURLToPath(new URL('../', import.meta.url)),
    configFile: false, server: { middlewareMode: true, hmr: false, ws: false, watch: null },
  })
  try {
    const { tr, termRegistry, installTerms } = await server.ssrLoadModule('/src/terms.ts')
    const { terms, layers } = termRegistry('professional')
    const cancel = tr('dialog.cancel')
    const original = tr('payment.reverse')
    activate({ terms })
    installTerms([{ terms: layers }])
    assert.equal(tr('payment.reverse'), 'Сторно')
    assert.equal(tr('cash.reverse'), 'Сторно')
    assert.equal(tr('dialog.cancel'), cancel)
    assert.equal(tr('payment.reverse.title', { amount: '500 ₽' }), 'Сторнировать платёж на 500 ₽?')
    assert.match(tr('cash.reverse.description', { date: '01.02.2026' }), /01\.02\.2026 останется в журнале/)
    assert.equal(tr('server.reversed'), 'Операция уже сторнирована')
    installTerms([])
    assert.equal(tr('payment.reverse'), original)
  } finally {
    await server.close()
  }
})
