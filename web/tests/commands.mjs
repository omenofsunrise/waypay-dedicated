import assert from 'node:assert/strict'
import { createElement as h } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

export async function testCommands(server) {
  const { commandRegistry, resolveCommands, matchCommands, eventShortcut, coreSections, Commands } =
    await server.ssrLoadModule('/src/commands.ts')
  const { HomeCommands } = await server.ssrLoadModule('/src/CommandCenter.tsx')
  const controller = new AbortController()
  const registry = commandRegistry('test', 'sales.read', controller.signal)
  const { command } = registry
  const yes = () => true
  const get = (can = yes) => resolveCommands(coreSections(can), [registry], can)
  const home = () => renderToStaticMarkup(h(Commands.Provider, { value: { items: get() } }, h(HomeCommands)))
  const original = home()
  assert.match(original, /Новая рассрочка.*Новый клиент/)
  assert.deepEqual(command.list().map(c => c.id),get().map(c => c.id))
  assert.throws(() => command('missing',{hidden:true}))
  assert.throws(() => command('sales/new',{href:'#clients'}))
  assert.throws(() => command({id:'invalid', label:'Test', href:'https://example.com'}))
  assert.throws(() => command({id:'invalid', label:'Test', shortcut:'A', run() {}}))
  assert.throws(() => command({id:'invalid', label:'Test', run() {}, dialog() {}}))
  command('clients/new',{hidden:true})
  command('sales/new',{label:'Договор',aliases:['новый заём'],shortcut:'Alt+N'})
  command('investors?action=investment',{home:true})
  command({id:'stock',label:'Поставка',permission:'sales.create',home:true,order:-1,
    aliases:['склад товар'],shortcut:'ctrl+shift+y',dialog: () => null})
  command({id:'another',label:'Тест',shortcut:'Alt+N',run() {}})
  assert.throws(() => command({id:'another',label:'Тест',run() {}}))
  assert.match(home(),/Поставка.*Договор.*инвестицию/i)
  assert.doesNotMatch(home(), /Новый клиент/)
  assert.equal(get().some(c => c.id === 'clients/new'),false)
  assert.equal(matchCommands(get(),'заем новый')[0].id,'sales/new')
  assert.equal(matchCommands(get(),'ТОВ склад')[0].id,'test:stock')
  assert.equal(get().find(c => c.id === 'test:another').shortcut,null)
  for (const denied of ['sales.read','sales.create']) {
    assert.equal(get(k => k !== denied).some(c => c.id === 'test:stock' || c.id === 'sales/new'), false)
  }
  assert.equal(get(k => k !== 'sales.cash').some(c => c.id === 'investors?action=investment'),false)
  const event = { code:'KeyY', key:'н', ctrlKey:true, shiftKey:true, getModifierState:()=>false }
  assert.equal(eventShortcut(event),'Ctrl+Shift+Y')
  for (const key of ['isComposing','repeat','defaultPrevented']) assert.equal(eventShortcut({...event,[key]:true}),undefined)
  controller.abort()
  assert.equal(home(), original)
  assert.throws(() => command('sales/new',{hidden:true}))
}
