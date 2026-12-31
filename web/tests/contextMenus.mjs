import assert from 'node:assert/strict'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

export async function testContextMenus(server, Workspace) {
  const { menuRegistry, visibleMenus } = await server.ssrLoadModule('/src/contextMenus.ts')
  const { useContextMenu } = await server.ssrLoadModule('/src/useContextMenu.tsx')
  const controller = new AbortController()
  const registry = menuRegistry('test', controller.signal)
  const { contextMenu } = registry
  const plugins = [registry]
  const data = { id: 'a', membership_id: 'a', amount: 5 }
  const action = { id: 'show', label: 'Показать', run() {}, icon: 'view' }
  const separator = { type: 'separator', id: 'line' }
  const all = () => true
  const none = () => false
  function Row({target}) {
    const menu = useContextMenu(target)
    return menu(target === 'payment' ? {sale:{}, payment:data} : data, 'test').button ?? null
  }
  const render = (target, can) => renderToStaticMarkup(h(Workspace.Provider, { value: { plugins, can } },h(Row,{target})))
  for (const target of ['client','contract','investor','payment','cash','employee','document']) {
    assert.equal(render(target, none), '')
    contextMenu(target, [
      { ...separator, id:'leading' }, action, separator,
      { ...action, id:'hidden', visible: () => false },
      { ...separator, id:'extra' },
      { id:'group', label:'Экспорт', permission:['read','export'], items: [
        separator, { ...action, visible: row => row.amount > 0 },
      ] },
      { ...separator, id:'trailing' },
    ])
    assert.match(render(target, none), /aria-haspopup="dialog"/)
    const items = visibleMenus(plugins,target,data,all)
    assert.deepEqual(items.map(i => i.item.id), ['show','line','group'])
    assert.equal(items[2].children.length, 1)
    assert.equal(visibleMenus(plugins,target,{amount:0},all).length,1)
    assert.equal(visibleMenus(plugins,target,data,p => p === 'read').length,1)
    assert.throws(() => contextMenu(target, action))
  }
  assert.throws(() => contextMenu('other',action))
  assert.throws(() => contextMenu('cash',{id:'broken', label:'broken', items:[]}))
  assert.throws(() => contextMenu('cash',{id:'broken', label:'broken', items:[action,action]}))
  assert.throws(() => contextMenu('cash',[{...action,id:'valid'},{id:'invalid'}]))
  assert.equal(visibleMenus(plugins,'cash',data,all).length,3)
  contextMenu('cash', { ...action, id:'error', visible: () => { throw Error() } })
  contextMenu('cash', { ...action, id:'first', order:-2 })
  assert.equal(visibleMenus(plugins,'cash',data,all)[0].item.id,'first')
  controller.abort()
  assert.equal(render('cash', all), '')
  assert.equal(render('client', none), '')
  assert.match(render('client', all), /aria-haspopup="dialog"/)
  assert.throws(() => contextMenu('client',{...action,id:'late'}))
}
