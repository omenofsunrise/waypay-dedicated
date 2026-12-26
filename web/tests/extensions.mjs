import assert from 'node:assert/strict'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'
import { activate } from '../../examples/reference/ui/index.js'
import * as React from 'react'

globalThis.document = { querySelector: () => null }
globalThis.window = { addEventListener() {}, clearTimeout }
const server = await createServer({
  configFile: false,
  server: { middlewareMode: true, ws: false, hmr: false, watch: null },
  optimizeDeps: { noDiscovery: true },
})
try {
  const { Page } = await server.ssrLoadModule('/src/Parts.tsx')
  const { Workspace } = await server.ssrLoadModule('/src/model.ts')
  const { extraFields } = await server.ssrLoadModule('/src/extra-fields.ts')
  const layers = []
  activate({
    React, Point: Page,
    field: key => 'wp:reference:' + key,
    page: (route, mode, render) => layers.push({ route, mode, render, order: 0 }),
    contractTab: (id, tab, render) => layers.push({ route: id, mode: 'after', render, tab, order: 0 }),
  })
  const plugin = (id, layers) => ({ plugin: { id, sha256: id, settings: {} }, layers })
  const plugins = [plugin('reference', layers)]
  const view = (route, data = {}, children) => renderToStaticMarkup(
    h(Workspace.Provider, { value: { plugins } }, h(Page, { route, data }, children)),
  )
  assert.match(view('contract.create.fields'), /name="wp:reference:code"/)
  assert.match(view('info'), /Не указан/)
  plugins.push(plugin('another', [{ route: 'reference.details', mode: 'after', render: ({data}) => data.code, order: 0 }]))
  assert.match(view('info', { extra: { 'wp:reference:code': 'CRM-1' } }), /CRM-1/)
  const replace = { route: 'contract', mode: 'replace', render: () => 'custom', order: 0 }
  plugins.push(plugin('one', [replace]))
  assert.equal(view('contract', {}, 'original'), 'custom')
  plugins.push(plugin('two', [replace]))
  assert.match(view('contract', {}, 'original'), /Конфликт.*original/)
  const form = new FormData()
  form.set('initial', '100')
  form.set('wp:reference:code', 'CRM-1')
  assert.deepEqual(extraFields(form), { 'wp:reference:code': 'CRM-1' })
  form.append('wp:reference:code', 'CRM-2')
  assert.throws(() => extraFields(form))
} finally {
  await server.close()
}
