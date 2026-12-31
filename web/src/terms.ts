import { ru } from './ru'

const cases = ['nominative','genitive','dative','accusative','instrumental','prepositional'] as const
type Case = typeof cases[number]
type Form = string | ({ other: string } & Partial<Record<Intl.LDMLPluralRule, string>>)
type Term = Form | Partial<Record<Case, Form>>
type Params = { count?: number; case?: Case; [key: string]: string | number | undefined }
type Layer = { id: string; priority: number; locale: string; values: Record<string, Term> }
const defaults: Record<string,Term> = ru
export const locale = Intl.getCanonicalLocales(globalThis.document?.documentElement?.lang || 'ru')[0]!
let active: Layer[] = []

export function installTerms(entries: { terms?: Layer[] }[]) {
  active = entries.flatMap(e => e.terms ?? [])
    .filter(l => l.locale === locale || l.locale === locale.split('-')[0])
    .sort((a,b) => b.priority - a.priority || Number(b.locale === locale) - Number(a.locale === locale)
      || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
}

function resolve(term: Term, lang: string, params: Params) {
  const form = typeof term === 'string' || 'other' in term ? term : term[params.case ?? 'nominative']
  if (!form || typeof form === 'string') return form
  const category = params.count === undefined ? 'other' : new Intl.PluralRules(lang).select(params.count)
  return form[category] ?? form.other
}

export function tr(key: string, params: Params = {}): string {
  if (!Object.hasOwn(defaults,key)) return key
  let text: string | undefined
  for (const layer of active) {
    if (Object.hasOwn(layer.values,key)) text = resolve(layer.values[key]!,layer.locale,params)
    if (text !== undefined) break
  }
  return (text ?? resolve(defaults[key]!,'ru',params) ?? key)
    .replace(/\{([\w.]+)(?::(\w+))?\}/g, (tag, name, form) => {
      if (form && name.startsWith('noun.')) return tr(name, { case: form })
      return Object.hasOwn(params,name) ? String(params[name] ?? '') : tag
    })
}

function checkText(text: string, key: string) {
  const original = JSON.stringify(defaults[key])
  for (const [token,name,form] of text.matchAll(/\{([\w.]+)(?::(\w+))?\}/g)) {
    if (form && name?.startsWith('noun.') && !key.startsWith('noun.') &&
        Object.hasOwn(defaults,name) && cases.some(c => c === form)) continue
    if (!original.includes(token)) throw TypeError('Unknown placeholder: ' + token)
  }
}

function validate(value: unknown, key: string, allowCases = true) {
  if (typeof value === 'string' && value.trim()) return checkText(value,key)
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    const entries = Object.entries(value)
    if ('other' in value && entries.every(([k,v]) =>
      /^(zero|one|two|few|many|other)$/.test(k) && typeof v === 'string' && v.trim())) {
      for (const [,v] of entries) checkText(v,key)
      return
    }
    if (allowCases && typeof defaults[key] === 'object' && !('other' in defaults[key]!) && entries.length && entries.every(([k]) => cases.some(c => c === k))) {
      for (const [,v] of entries) validate(v,key,false)
      return
    }
  }
  throw TypeError('Invalid term: ' + key)
}

export function termRegistry(id: string) {
  const layers: Layer[] = []
  function register(values: Record<string,Term>, options: {locale?: string; priority?: number} = {}) {
    const priority = options.priority ?? 0
    const language = Intl.getCanonicalLocales(options.locale ?? 'ru')[0]
    const copy = structuredClone(values)
    if (!language || !Number.isFinite(priority) || !Object.keys(copy).length) throw TypeError('Invalid terms')
    for (const [key,value] of Object.entries(copy)) {
      if (!Object.hasOwn(defaults,key)) throw RangeError('Unknown term: ' + key)
      validate(value,key)
    }
    layers.unshift({id,priority,locale:language,values:copy})
  }
  const terms = Object.freeze(Object.assign(register,{ list: () => structuredClone(defaults) }))
  return {terms,layers}
}
