import assert from 'node:assert/strict'

export async function testDocumentTypes(server) {
  const {documentTypeRegistry,kinds,kindLabel,withDocuments,passport,registration} =
    await server.ssrLoadModule('/src/documentTypes.ts')
  const controller = new AbortController()
  const registry = documentTypeRegistry('test',controller.signal)
  registry.documentType({id:'license',label:'Права',value:'Водительское удостоверение'})
  assert.equal(kinds([registry]).length,3)
  assert.equal(kindLabel(passport,[]),'Паспорт — главная страница')
  assert.equal(kindLabel('Водительское удостоверение',[registry]),'Права')
  assert.equal(kindLabel('Водительское удостоверение',[]),'Водительское удостоверение')
  assert.throws(()=>registry.documentType({id:'license',label:'Дубликат'}))
  controller.abort()
  assert.throws(()=>registry.documentType({id:'card',label:'Карта'}))
  const person = {extra:{'wp:demo:ref':'42'}}
  const data = new FormData()
  data.set('doc:0:kind',passport)
  assert.equal(withDocuments(person,data),person)
  data.set('doc:0:series','0301')
  assert.throws(()=>withDocuments(person,data))
  data.set('doc:0:number','001233')
  data.set('doc:3:kind',registration)
  data.set('doc:1:kind',registration)
  data.set('doc:3:files',new Blob(['test']),'test.pdf')
  const payload = withDocuments(person,data)
  assert.deepEqual(JSON.parse(payload.get('person')),person)
  assert.equal(payload.get('doc:1:files').name,'test.pdf')
  assert.equal(payload.get('doc:1:kind'),registration)
  assert.equal(payload.get('doc:1:number'),'')
  assert.equal(payload.get('doc:0:number'),'001233')
  assert.equal(payload.get('document_count'),'2')
}
