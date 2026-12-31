import { testCommands } from './commands.mjs'
import { testSearch } from './searchProviders.mjs'
import { testContextMenus } from './contextMenus.mjs'
import { testActions } from './actions.mjs'
import { testElements } from './elements.mjs'
import { activate as activateFinance } from '../../examples/finance/ui/index.js'
import { activate as warehouse } from '../../examples/warehouse/ui/index.js'
import assert from 'node:assert/strict'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'
import { activate as activateReview } from '../../examples/review/ui/index.js'
import { activate as activateTill } from '../../examples/till/ui/index.js'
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
  const { Page, Slots } = await server.ssrLoadModule('/src/Parts.tsx')
  const { Workspace } = await server.ssrLoadModule('/src/model.ts')
  await testElements(server, Workspace)
  await testContextMenus(server, Workspace)
  await testSearch(server)
  await (await import('./theme.mjs')).testTheme(server)
  await (await import('./notifications.mjs')).testNotifications(server)
  await (await import('./documentTypes.mjs')).testDocumentTypes(server)
  const { monthlyPayment, calculateDeposit } = await server.ssrLoadModule('/src/pricing.ts')
  assert.equal(monthlyPayment(12000000,'6 000',4),2850000)
  assert.equal(monthlyPayment(10000,'0',3),3334)
  assert.equal(monthlyPayment(120000,calculateDeposit(120000,{source:'percent',value:'25'}).amount,12),7500)
  assert.equal(monthlyPayment(100,'0,95',6),null)
  for (const n of [0,-1,1.2,121,NaN]) assert.equal(monthlyPayment(100,'',n),null)
  await testCommands(server)
  await (await import('./widgets.mjs')).testWidgets(server)
  const { extraFields } = await server.ssrLoadModule('/src/extra-fields.ts')
  const { entityClient } = await server.ssrLoadModule('/src/entities.ts')
  const controller = new AbortController()
  const entity = entityClient('warehouse', controller.signal)
  assert.throws(() => entity('../other'))
  const views = {}
  const { useInfiniteList } = await server.ssrLoadModule('/src/InfiniteList.tsx')
  const { searchRegistry } = await server.ssrLoadModule('/src/searchProviders.ts')
  const search = searchRegistry('warehouse', 'sales.read', controller.signal)
  const { commandRegistry } = await server.ssrLoadModule('/src/commands.ts')
  const commands = commandRegistry('warehouse', 'sales.read', controller.signal)
  const { widgetRegistry } = await server.ssrLoadModule('/src/widgets.ts')
  const widgets = widgetRegistry('warehouse', 'sales.read', controller.signal)
  warehouse({ React, widget: widgets.widget, entity, useInfiniteList, command: commands.command, searchProvider: search.searchProvider, register: (slot, view) => { views[slot] = view } })
  assert.equal(widgets.widgets[0].id, 'warehouse:pending')
  assert.equal(commands.commands[0].options.id, 'warehouse:new_product')
  assert.equal(search.providers[0].id, 'products')
  const warehousePage = can => renderToStaticMarkup(h(Workspace.Provider, { value: { can } },
    h(Slots, { list: [{ plugin: { sha256: 'warehouse' }, views }], slot: 'page' })))
  assert.match(warehousePage(() => true), /Добавить товар в каталог/)
  assert.doesNotMatch(warehousePage(() => false), /Добавить товар в каталог/)
  controller.abort()
  await assert.rejects(entity('products').list())
  const layers = []
  activate({
    React, Point: Page,
    field: key => 'wp:reference:' + key,
    page: (route, mode, render) => layers.push({ route, mode, render, order: 0 }),
    contractTab: (id, tab, render) => layers.push({ route: id, mode: 'after', render, tab, order: 0 }),
  })
  const plugin = (id, layers) => ({ plugin: { id, sha256: id, settings: {} }, layers })
  const { Navigation } = await server.ssrLoadModule('/src/Navigation.tsx')
  const menu = layers => renderToStaticMarkup(h(Workspace.Provider, {
    value: { plugins: [plugin('menu', layers)], user: { owner: true } },
  }, h(Navigation, {
    items: ['overview', 'sales', 'settings', 'module/demo'].map(id => ({ id, title: id, icon: 'svg' })),
    current: 'sales', hash: 'sales/123',
  })))
  await testActions(server, Workspace, menu)
  const standard = menu([])
  assert.match(standard, /href="#sales" aria-current="page"/)
  assert.match(standard, /<header.*href="#settings".*<\/header>/)
  assert.match(standard, /<nav.*href="#module\/demo".*<\/nav>/)
  const customized = menu([
    { route: 'navigation.item.overview', mode: 'replace', order: 0, render: () => null },
    { route: 'navigation.item.sales', mode: 'replace', order: 0,
      render: ({ data }) => h('a', { href: data.href }, data.active && 'Договоры') },
    { route: 'sidebar.items', mode: 'after', order: 0, render: () => h('a', { href: '#extra' }, 'Дополнительно') },
    { route: 'navigation.toolbar', mode: 'before', order: 0, render: () => h('button', null, 'Отчёт') },
  ])
  assert.doesNotMatch(customized, /href="#overview"/)
  assert.match(customized, /href="#sales">Договоры/)
  assert.match(customized, /href="#extra"/)
  assert.match(customized, /<header.*Отчёт.*<\/header>/)
  assert.equal(menu([]), standard)
  const plugins = [plugin('reference', layers)]
  const view = (route, data = {}, children) => renderToStaticMarkup(
    h(Workspace.Provider, { value: { plugins, can: () => true } }, h(Page, { route, data }, children)),
  )
  assert.match(view('contract.create.fields'), /name="wp:reference:code"/)
  assert.match(view('info'), /Не указан/)
  plugins.push(plugin('another', [{ route: 'reference.details', mode: 'after', render: ({data}) => data.code, order: 0 }]))
  assert.match(view('info', { extra: { 'wp:reference:code': 'CRM-1' } }), /CRM-1/)
  const till = []
  activateTill({
    React, field: key => 'wp:till:' + key,
    page: (route, mode, render) => till.push({ route, mode, render, order: 0 }),
  })
  plugins.push(plugin('till', till))
  assert.match(view('payment.method.till.terminal'), /name="wp:till:receipt"/)
  const payment = { method: 'till:terminal', extra: { 'wp:till:receipt': '123' } }
  assert.match(view('payment.history', { payment }), /Чек №123/)
  assert.equal(view('payment.history', { payment: { ...payment, method: 'cash' } }), '')
  const { contributions } = await server.ssrLoadModule('/src/contributions.ts')
  const review = []
  const registry = contributions('review', review, new AbortController().signal)
  activateReview({ ...registry, id: 'review', field: key => 'wp:review:' + key })
  plugins.push(plugin('review', review))
  assert.match(view('client.fields', { extra: { 'wp:review:manager': 'Анна' } }), /value="Анна"/)
  assert.equal(view('column.clients.review.manager', { extra: { 'wp:review:manager': 'Анна' } }), 'Анна')
  assert.match(view('contract.actions', { balance: 100 }), /На проверку/)
  assert.match(view('contract.actions', { balance: 100, stages: { review: { code: 'pending' } } }), /Завершить проверку/)
  assert.equal(view('contract.actions', { balance: 0 }), '')
  assert.throws(() => registry.formField('client', { id: 'manager', label: 'Дубль' }))
  const finance = []
  activateFinance({ ...contributions('finance', finance, new AbortController().signal), id: 'finance' })
  plugins.push(plugin('finance', finance))
  assert.match(view('contract.actions', { balance: 100 }), /Штраф 10%/)
  assert.doesNotMatch(view('contract.actions', { balance: 100, stages: { finance: { code: 'fee' } } }), /Штраф/)
  assert.equal(view('contract.actions', { balance: 0 }), '')
  const { scheduleRows } = await server.ssrLoadModule('/src/schedule-rows.ts')
  const rows = scheduleRows({ paid: 100, lines: [
    { amount: 100, covered: 0, due: '2024-01-01' },
    { amount: 100, covered: 100, due: '2024-02-01' },
  ] }, '2024-01-02')
  assert.deepEqual(rows.map(row => [row.covered, row.days]), [[0, 1], [100, 0]])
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
