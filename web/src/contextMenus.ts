import { allowed, validateAction, type ActionOptions } from './actions'
import type { LayerProps, Points, Loaded } from './plugins'
import type { Person, Doc } from './Clients'
import type { Staff } from './model'
import type { Investor } from './Investors'
import type { Entry } from './Cash'
import type { Summary } from './Contracts'
import { tr } from './terms'

export type MenuTargets = {
  client: Person
  contract: Summary
  payment: Points['payment.history']
  investor: Investor
  cash: Entry
  employee: Staff
  document: Doc
}
export type MenuTarget = keyof MenuTargets
const targets: Record<MenuTarget, true> = {
  client: true, contract: true, payment: true, investor: true, cash: true, employee: true, document: true,
}
type Base<T> = ActionOptions<T> & { id: string }
type MenuItem<T> = Base<T> & (
  | { type: 'separator' }
  | { label: string; items: MenuItem<T>[] }
  | { label: string; run: (context: LayerProps<T>) => void | Promise<void> }
)
type Item = MenuItem<unknown>
export type MenuRegistration = {
  target: MenuTarget
  item: Item
  module: string
  signal: AbortSignal
}
function validate(item: Item, ids: Set<string>) {
  const invalid = () => Error(tr('extension.bad_menu'))
  if (!item || typeof item !== 'object' || typeof item.id !== 'string' ||
      !/^[a-z][a-z0-9_-]*$/.test(item.id) || ids.has(item.id)) throw invalid()
  ids.add(item.id)
  validateAction(item)
  if ('type' in item) {
    if (item.type !== 'separator' || 'items' in item || 'run' in item) throw invalid()
  } else {
    if (!item.label) throw invalid()
    if ('items' in item) {
      if ('run' in item || item.confirm || !Array.isArray(item.items) || !item.items.length) throw invalid()
      const siblings = new Set<string>()
      for (const child of item.items) validate(child, siblings)
    } else if (typeof item.run !== 'function') throw invalid()
  }
}
function copy(item: Item): Item {
  return 'items' in item ? { ...item, items: item.items.map(copy) } : { ...item }
}

export function menuRegistry(module: string, signal: AbortSignal) {
  const menus: MenuRegistration[] = []
  function contextMenu<K extends MenuTarget>(target: K, options: MenuItem<MenuTargets[K]> | MenuItem<MenuTargets[K]>[]) {
    if (signal.aborted) throw Error(tr('extension.disabled'))
    if (!Object.hasOwn(targets,target)) throw Error(tr('extension.bad_menu'))
    const items = (Array.isArray(options) ? options : [options]) as Item[]
    const ids = new Set(menus.filter(m => m.target === target).map(m => m.item.id))
    for (const item of items) validate(item,ids)
    for (const item of items) menus.push({ target, module, signal, item: copy(item) })
  }
  return { menus, contextMenu }
}

export type MenuNode = MenuRegistration & { children?: MenuNode[] }
export function visibleMenus(plugins: Loaded[], target: MenuTarget, data: unknown, can: LayerProps['can']) {
  function resolve(entries: MenuRegistration[]): MenuNode[] {
    const result: MenuNode[] = []
    entries.sort((a,b) => (a.item.order ?? 0) - (b.item.order ?? 0) || a.module.localeCompare(b.module))
    for (const entry of entries) {
      const { item, signal } = entry
      if (signal.aborted) continue
      try {
        if (!allowed(item,data,can)) continue
      } catch { continue }
      if ('type' in item) {
        const last = result.at(-1)
        if (!last || 'type' in last.item) continue
      }
      if ('items' in item) {
        const children = resolve(item.items.map(child => ({ ...entry, item: child })))
        if (children.length) result.push({ ...entry, children })
      } else result.push(entry)
    }
    const last = result.at(-1)
    if (last && 'type' in last.item) result.pop()
    return result
  }
  return resolve(plugins.flatMap(p => p.menus?.filter(m => m.target === target) ?? []))
}
