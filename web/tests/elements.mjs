import { testTerms } from './terms.mjs'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import ts from 'typescript'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

// Collect static Page and Ui bindings without relying on HTML or CSS.
function bindings() {
  const ids = new Set()
  const src = new URL('../src/', import.meta.url)
  for (const file of readdirSync(src).filter(f => f.endsWith('.tsx'))) {
    const source = ts.createSourceFile(file, readFileSync(new URL(file, src), 'utf8'), ts.ScriptTarget.Latest)
    function visit(node) {
      if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
        const tag = node.tagName.getText(source)
        const prop = tag === 'Ui' ? 'id' : tag === 'Page' ? 'route' : null
        const attr = prop && node.attributes.properties.find(p => p.name?.text === prop)
        const value = attr?.initializer
        if (value && ts.isStringLiteral(value)) ids.add(value.text)
        if (value && ts.isJsxExpression(value) && value.expression && ts.isConditionalExpression(value.expression)) {
          for (const branch of [value.expression.whenTrue, value.expression.whenFalse])
            if (ts.isStringLiteral(branch)) ids.add(branch.text)
        }
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
  }
  // These points are rendered through loops over the built-in navigation and tabs.
  for (const item of ['overview', 'sales.new', 'sales', 'clients', 'investors', 'employees', 'settings'])
    ids.add('navigation.item.' + item)
  for (const tab of ['all', 'mine', 'overdue', 'archive', 'terminated']) ids.add('sales.tab.' + tab)
  for (const tab of ['client', 'payments', 'goods', 'guarantors', 'comments']) ids.add('contract.tab.' + tab)
  return ids
}

export async function testElements(server, Workspace) {
  const { elements } = await server.ssrLoadModule('/src/elements.ts')
  const { Ui } = await server.ssrLoadModule('/src/Parts.tsx')
  const { Reverse } = await server.ssrLoadModule('/src/CashFields.tsx')
  const all = elements.list()
  const ids = new Set(all.map(item => item.id))
  assert.equal(ids.size, all.length)
  assert.deepEqual(ids, bindings())
  assert.ok(Object.isFrozen(all) && Object.isFrozen(elements))
  assert.equal(elements.get('missing'), undefined)
  assert.equal(elements.has('constructor'), false)
  for (const item of all) {
    assert.ok(Object.isFrozen(item))
    assert.ok(item.label.trim())
    assert.match(item.id, /^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)*$/)
    assert.equal(elements.get(item.id), item)
    assert.ok(elements.has(item.id))
    assert.equal(item.scope, item.id.split('.')[0])
  }
  assert.deepEqual(elements.list({ scope: 'payment', kind: 'button' }).map(x => x.id).sort(),
    ['payment.reverse', 'payment.submit'])
  const layers = []
  function render(children, allowed = true) {
    return renderToStaticMarkup(h(Workspace.Provider, { value: {
      can: () => allowed, plugins: [{ plugin: { id: 'terms', sha256: 'demo' }, layers }],
    } }, children))
  }
  const reverse = h(Reverse, { payment: true, id: 'test', amount: 10000, paidOn: '2026-01-01', closed: false })
  const original = render(reverse)
  await testTerms(server, render, reverse)
  assert.match(original, />Отменить<\/button>/)
  const ctx = { elements, page: (route, mode, render) => layers.push({ route, mode, render, order: 0 }) }
  const entry = ctx.elements.get('payment.reverse')
  ctx.page(entry.id, 'replace', ({ data, element }) => {
    assert.equal(element, entry)
    assert.equal(data.amount, 10000)
    assert.equal(typeof data.openDialog, 'function')
    return h('button', { type: 'button', onClick: data.openDialog }, 'Сторно')
  })
  assert.match(render(reverse), />Сторно<\/button>/)
  assert.equal(render(reverse, false), '')
  assert.doesNotMatch(render(h(Reverse, { ...reverse.props, payment: false })), /Сторно/)
  layers.length = 0
  assert.equal(render(reverse), original)
  for (const kind of ['button', 'tab', 'menu', 'field', 'table', 'widget']) {
    const { id } = elements.list({ kind })[0]
    ctx.page(id, 'wrap', ({ children, element }) => h('div', null, element.id, children))
    assert.equal(render(h(Ui, { id }, 'core')), '<div>' + id + 'core</div>')
  }
}
