import assert from 'node:assert/strict'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

export async function testActions(server, Workspace, menu) {
  const { contributions } = await server.ssrLoadModule('/src/contributions.ts')
  const { Reverse } = await server.ssrLoadModule('/src/CashFields.tsx')
  const { configureButton } = await server.ssrLoadModule('/src/actions.tsx')
  const layers = []
  const controller = new AbortController()
  const { action } = contributions('buttons', layers, controller.signal)
  const plugins = [{ plugin: { id: 'buttons', sha256: 'demo' }, layers }]
  const render = (amount, can = () => true) => renderToStaticMarkup(
    h(Workspace.Provider, { value: { plugins, can } },
      h(Reverse, { payment: true, id: 'one', amount, paidOn: '2026-01-01' })))
  const original = render(500)
  assert.throws(() => action('unknown', { hidden: true }))
  assert.throws(() => action('overview.balance', { hidden: true }))
  assert.throws(() => action('payment.reverse', { color: 'url(x)' }))
  assert.throws(() => action('payment.reverse', { icon: 'missing' }))
  assert.throws(() => action('payment.reverse', { placement: 'toolbar' }))
  action('payment.reverse', { label: 'Сторно', icon: 'undo', color: '#123456',
    visible: data => data.amount > 0, permission: 'extra', order: -2 })
  assert.throws(() => action('payment.reverse', { label: 'Повтор' }))
  assert.match(render(500), /background:#123456.*order:-2.*<svg.*Сторно<\/button>/)
  assert.doesNotMatch(render(0), /Сторно/)
  assert.doesNotMatch(render(500, key => key !== 'extra'), /Сторно/)
  for (const [id, order] of [['second', 2], ['first', 1]]) {
    action('payment.reverse', { id, order, label: id, position: 'before', run() {} })
  }
  assert.match(render(500), /first.*second.*Сторно/)
  assert.equal(render(500, key => key !== 'sales.reverse'), '')
  action('navigation.item.sales', { placement: 'toolbar', label: 'Договоры', order: -5 })
  action('navigation.item.overview', { hidden: true })
  action('navigation.item.clients', { placement: 'toolbar' })
  const html = menu(layers)
  assert.match(html, /<header.*href="#sales".*Договоры.*href="#settings".*<\/header>/)
  assert.doesNotMatch(html, /href="#(overview|clients)"|<nav.*href="#sales"/)
  controller.abort()
  assert.doesNotMatch(render(500), /first|second/)
  layers.length = 0
  assert.equal(render(500), original)

  const button = h('button', { type: 'submit', name: 'save', disabled: true, onClick() {} }, 'OK')
  const patched = configureButton(button, [{ confirm: d => d.prompt }], { prompt: 'Сохранить?' }, () => true, 'client.save')
  for (const key of ['disabled', 'type', 'name', 'onClick']) assert.equal(patched.props[key], button.props[key])
  const prior = window.confirm
  try {
    for (const answer of [false,true]) {
      let prompt, canceled = false, stopped = false
      window.confirm = text => { prompt = text; return answer }
      patched.props.onClickCapture({ preventDefault() { canceled = true }, stopPropagation() { stopped = true } })
      assert.equal(prompt, 'Сохранить?')
      assert.equal(canceled, !answer)
      assert.equal(stopped, !answer)
    }
  } finally { window.confirm = prior }
}
