import assert from 'node:assert/strict'

export async function testWidgets(server) {
  const { widgetRegistry, arrange, catalog, move } = await server.ssrLoadModule('/src/widgets.ts')
  const controller = new AbortController()
  const registry = widgetRegistry('warehouse','sales.read',controller.signal)
  const { widget } = registry
  const all = () => true
  const items = () => catalog([registry],all).items
  assert.deepEqual(widget.list(),items())
  widget('overview.limit',{hidden:true})
  widget('overview.balance',{size:'medium',order:-1})
  widget({id:'pending',title:'Pending',permission:'sales.create',render:()=>null})
  assert.throws(()=>widget('overview.unknown',{hidden:true}))
  assert.throws(()=>widget('overview.search',{size:'giant'}))
  assert.throws(()=>widget({id:'pending',title:'Duplicate',render:()=>null}))
  assert.equal(catalog([registry],p=>p==='sales.read').sources.size,0)
  assert.equal(items()[0].id,'overview.balance')
  assert.equal(items()[0].size,'medium')
  assert.ok(!items().some(w=>w.id==='overview.limit'))
  const saved = move(items(),items().length-1,0)
  saved[0] = {...saved[0],hidden:true,size:'full'}
  assert.deepEqual(arrange(items(),saved),saved)
  assert.deepEqual(arrange(items(),[]),items())
  assert.deepEqual(arrange(catalog([registry],()=>false).items,saved).map(w=>w.id),['overview.search'])
  controller.abort()
  assert.deepEqual(items(),widget.list())
  assert.throws(()=>widget('overview.search',{hidden:true}))
}
