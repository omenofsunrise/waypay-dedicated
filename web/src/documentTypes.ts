import { tr } from './terms'
import type { Loaded } from './plugins'

export const passport = 'Паспорт'
export const registration = 'Паспорт — страница регистрации'
type Kind = { id: string; label: string; value: string; numbered?: boolean }
function standard(): Kind[] {
  return [
    {id:'passport', value:passport, numbered:true, label:tr('document.main')},
    {id:'registration', value:registration, label:tr('document.registration')},
  ]
}
export function documentTypeRegistry(module: string, signal: AbortSignal) {
  const documentTypes: Kind[] = []
  function register({id,label,value,numbered=false}: Omit<Kind,'value'> & {value?: string}) {
    signal.throwIfAborted()
    const key = module + ':' + id
    const stored = value ?? label
    if (typeof numbered !== 'boolean' || typeof id !== 'string' || !/^[a-z][a-z0-9_-]{0,63}$/.test(id) ||
        [label,stored].some(s => typeof s !== 'string' || !s.trim() || s.length > 120 || s !== s.trim()) ||
        [...standard(),...documentTypes].some(k => k.id === key || k.value === stored))
      throw Error(tr('document.invalid_type'))
    documentTypes.push({id:key,label,value:stored,numbered})
  }
  return { documentTypes, documentType:Object.assign(register,{ list:standard }) }
}
export function kinds(plugins: Loaded[]) {
  const result = standard()
  for (const plugin of plugins) for (const item of plugin.documentTypes ?? [])
    if (!result.some(k => k.value === item.value)) result.push(item)
  return result
}
export function kindLabel(kind: string, plugins: Loaded[]) {
  return kinds(plugins).find(item => item.value === kind)?.label ?? kind
}

// Preserve the JSON-only API when no document was entered.
export function withDocuments(person: object, data: FormData) {
  const body = new FormData()
  const prefixes = new Set<string>()
  for (const key of data.keys()) {
    const prefix = key.match(/^doc:\d+:/)?.[0]
    if (prefix) prefixes.add(prefix)
  }
  let index = 0
  for (const prefix of prefixes) {
    const text = (key:string) => String(data.get(prefix+key) ?? '').trim()
    const files = data.getAll(prefix+'files').filter((file): file is File => typeof file !== 'string' && !!file.name)
    const fields = ['series','number','issued_on','issuer']
    if ((prefix==='doc:0:' || prefix==='doc:1:') && !files.length && !fields.some(text) &&
        [passport,registration].includes(text('kind'))) continue
    if (!text('kind') || (!text('number') && (text('kind') === passport || !files.length))) throw Error(tr('document.missing'))
    for (const key of ['kind',...fields]) body.set('doc:'+index+':'+key,text(key))
    for (const file of files) body.append('doc:'+index+':files',file)
    index++
  }
  if (!index) return person
  body.set('document_count',String(index))
  body.set('person',JSON.stringify(person))
  return body
}
