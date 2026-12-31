import assert from 'node:assert/strict'

export async function testSearch(server) {
  const { searchRegistry, searchPage, availableSearch } = await server.ssrLoadModule('/src/searchProviders.ts')
  const controller = new AbortController()
  const registry = searchRegistry('inventory', 'sales.read', controller.signal)
  const { searchProvider } = registry
  const calls = []
  const source = {
    id:'goods', label:'Товары', permission: ['sales.cash','sales.create'],
    search: async ({ query, offset, limit }) => {
      calls.push({query, offset, limit})
      return {total:30,items:[{id:'one/two',title:'Товар'}]}
    },
  }
  searchProvider(source)
  searchProvider({ ...source, id:'stock', priority:10, href:item => '#clients/' + encodeURIComponent(item.id) })
  assert.throws(() => searchProvider(source))
  assert.throws(() => searchProvider({...source,id:'broken',priority:NaN}))
  const can = () => true
  const batch = {query:'Телефон',offset:24,limit:6,signal:new AbortController().signal}
  const providers = availableSearch([registry],can)
  assert.deepEqual(providers.map(p => p.key),['extension:inventory:stock','extension:inventory:goods'])
  for (const denied of ['sales.read','sales.cash','sales.create']) {
    const allow = permission => permission !== denied
    assert.deepEqual(availableSearch([registry],allow),[])
    await assert.rejects(searchPage(providers[0],batch,allow))
  }
  assert.equal(calls.length,0)
  assert.equal((await searchPage(providers[0],batch,can)).items[0].href,'#clients/one%2Ftwo')
  assert.deepEqual(calls[0],{query:'Телефон',offset:24,limit:6})
  assert.equal((await searchPage(providers[1],batch,can)).items[0].href,'#module/inventory?record=one%2Ftwo')
  await assert.rejects(searchPage({...providers[0],href:()=> 'https://example.com'},batch,can))
  await assert.rejects(searchPage({...providers[0],search:async()=>({total:1,items:[{}]})},batch,can))
  const pending = searchPage(providers[0],batch,can)
  controller.abort()
  await assert.rejects(pending)
  assert.deepEqual(availableSearch([registry],can),[])
}
