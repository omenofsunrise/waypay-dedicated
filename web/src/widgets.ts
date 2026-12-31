import type { ComponentType } from 'react'
import type { Loaded } from './plugins'
import { tr } from './terms'

export const sizes = ['small','medium','half','full'] as const
export type Size = typeof sizes[number]
export type Position = { id: string; size: Size; hidden: boolean }
export type Widget = Position & { title: string; order: number }
type Can = (key: string) => boolean
type LoadContext = { can: Can; signal: AbortSignal }
type Options<T> = {
  id: string; title: string; size?: Size; order?: number; permission?: string | string[]
  load?: (props: LoadContext) => Promise<T>
  render: ComponentType<{ data: T; can: Can; refresh: () => void }>
}
type Patch = { hidden?: boolean; size?: Size; order?: number }
export type Registration = {
  id: string; signal: AbortSignal; permissions: string[]
  patch?: Patch; custom?: Options<unknown>
}

const core = {
  'overview.search': ['full',0,''],
  'overview.limit': ['small',10,'sales.cash'],
  'overview.balance': ['small',20,'sales.read'],
  'overview.overdue': ['small',30,'sales.read'],
  'overview.income': ['small',40,'sales.cash'],
  'overview.expense': ['small',50,'sales.cash'],
  'overview.due': ['full',60,'sales.read'],
  'overview.latest': ['full',70,'sales.read'],
  'overview.overdue_contracts': ['full',80,'sales.read'],
  'overview.recent_clients': ['full',90,'people.read'],
} as const
type Standard = keyof typeof core

function standardWidgets(can: Can): Widget[] {
  return Object.entries(core).flatMap(([id,[size,order,permission]]) =>
    permission && !can(permission) ? [] : [{id, size, order, hidden:false, title:tr(id).replace(/ ·$/, '')}])
}

export function widgetRegistry(module: string, permission: string, signal: AbortSignal) {
  const widgets: Registration[] = []
  function register<T = undefined>(options: Options<T>): void
  function register(id: Standard, patch: Patch): void
  function register<T>(input: Options<T> | Standard, patch?: Patch) {
    signal.throwIfAborted()
    const invalid = () => Error(tr('widget.invalid'))
    const options = typeof input === 'string' ? patch : input
    if (!options || typeof options !== 'object' ||
        (options.order !== undefined && !Number.isSafeInteger(options.order)) ||
        (options.size !== undefined && !sizes.includes(options.size))) throw invalid()
    const id = typeof input === 'string' ? input : module + ':' + input.id
    if (widgets.some(w => w.id === id)) throw invalid()
    if (typeof input === 'string') {
      if (!Object.hasOwn(core,input) || !patch || Object.keys(patch).some(k => !['hidden','size','order'].includes(k)) ||
          (patch.hidden !== undefined && typeof patch.hidden !== 'boolean')) throw invalid()
      widgets.push({id, signal, permissions:[permission], patch:{...patch}})
    } else {
      const extra = input.permission ?? []
      const permissions = [permission, ...(Array.isArray(extra) ? extra : [extra])]
      if (typeof input.id !== 'string' || !/^[a-z][a-z0-9_-]{0,63}$/.test(input.id) || id.length > 256 ||
          typeof input.title !== 'string' || !input.title.trim() || typeof input.render !== 'function' ||
          (input.load !== undefined && typeof input.load !== 'function') ||
          permissions.some(p => typeof p !== 'string' || !p.trim())) throw invalid()
      widgets.push({id, signal, permissions, custom:{...input} as Options<unknown>})
    }
  }
  return { widgets, widget: Object.freeze(Object.assign(register,{ list: () => standardWidgets(() => true) })) }
}

export function catalog(plugins: Loaded[], can: Can) {
  const items = standardWidgets(can)
  const sources = new Map<string,Registration>()
  for (const plugin of plugins) {
    for (const source of plugin.widgets ?? []) {
      const { id, custom, patch, permissions, signal } = source
      if (signal.aborted || !permissions.every(can)) continue
      if (custom) {
        items.push({id, title:custom.title, size:custom.size ?? 'half', order:custom.order ?? 100, hidden:false})
        sources.set(id,source)
      } else if (patch) {
        const item = items.find(w => w.id === id)
        if (!item) continue
        if (patch.hidden) item.hidden = true
        item.size = patch.size ?? item.size
        item.order = patch.order ?? item.order
      }
    }
  }
  return { items: items.filter(w => !w.hidden).sort((a,b) => a.order - b.order), sources }
}

export function arrange(items: Widget[], layout: Position[]): Widget[] {
  const remaining = new Map(items.map(item => [item.id,item]))
  const result: Widget[] = []
  for (const entry of layout) {
    const item = remaining.get(entry.id)
    if (!item) continue
    result.push({...item,size:entry.size,hidden:entry.hidden})
    remaining.delete(item.id)
  }
  return result.concat([...remaining.values()])
}

export function move(items: Widget[], from: number, to: number) {
  const result = items.slice()
  if (from >= 0 && from < items.length && to >= 0 && to < items.length)
    result.splice(to,0,result.splice(from,1)[0]!)
  return result
}
