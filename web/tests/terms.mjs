import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'

export async function testTerms(server, render, reverse) {
  const { termRegistry, installTerms, tr } = await server.ssrLoadModule('/src/terms.ts')
  const base = render(reverse)
  const { terms, layers } = termRegistry('professional')
  const catalog = terms.list()
  const src = new URL('../src/', import.meta.url)
  for (const file of readdirSync(src).filter(f => /\.tsx?$/.test(f))) {
    for (const [,key] of readFileSync(new URL(file,src),'utf8').matchAll(/\btr\('([^']+)'/g))
      assert.ok(Object.hasOwn(catalog,key), file + ': ' + key)
  }
  for (const [count,word] of [[1,'месяц'],[2,'месяца'],[5,'месяцев'],[11,'месяцев'],[21,'месяц']])
    assert.equal(tr('contract.months',{count}), count + ' ' + word)
  assert.equal(tr('client.menu.delete_message',{name:'$&{name}'}).includes('$&{name}'),true)
  assert.throws(() => terms({'missing.key':'test'}))
  assert.throws(() => terms({'payment.reverse.title':'{total}'}))
  assert.throws(() => terms({'contract.months':{few:'test'}}))
  assert.equal(layers.length,0)
  const input = {
    'payment.reverse':'Сторно',
    'payment.reverse.title':'Сторнировать {amount}?',
    'noun.client':{instrumental:'заёмщиком'},
    'contract.months':{one:'{count} м.',other:'{count} мес.'},
  }
  terms(input)
  input['payment.reverse'] = 'edited'
  assert.equal(render(reverse),base)
  const other = termRegistry('other')
  other.terms({'payment.reverse':'override'}, {priority:10})
  other.terms({'payment.reverse':'Reverse'}, {priority:20,locale:'en'})
  installTerms([{terms:other.layers},{terms:layers}])
  assert.equal(tr('payment.reverse'),'override')
  installTerms([{terms:layers}])
  assert.equal(tr('client.menu.title',{name:'Иван'}),'Действия с заёмщиком Иван')
  assert.equal(tr('noun.client',{case:'instrumental'}),'заёмщиком')
  assert.equal(tr('noun.client',{case:'genitive'}),'клиента')
  assert.equal(tr('contract.months',{count:2}),'2 мес.')
  assert.equal(tr('cash.reverse'),'Отменить')
  assert.match(render(reverse),/>Сторно<\/button>/)
  assert.match(render(reverse),/Сторнировать 100/)
  installTerms([])
  assert.equal(render(reverse),base)
}
