import { createContext, type ComponentType } from 'react'
import { FilePenLine, UserRoundPlus, FilePlus2, ContactRound, Wallet, UsersRound, Settings2 } from 'lucide-react'
import { validateAction, allowed, type ActionOptions } from './actions'
import { cashActions } from './financeActions'
import type { Action } from './model'
import type { Loaded } from './plugins'
import { tr } from './terms'

type Can = (permission: string) => boolean
type CommandContext = { can: Can; open: (action: Action) => void; reload: () => void; signal: AbortSignal }
type Presentation = Pick<ActionOptions<never>, 'icon' | 'color' | 'order' | 'hidden'> & {
  label?: string; aliases?: string[]; shortcut?: string | null; home?: boolean
}
type Custom = Presentation & {
  id: string; label: string; permission?: string | string[]
  href?: string
  run?: (context: CommandContext) => void | Promise<void>
  dialog?: ComponentType<CommandContext & { close: () => void }>
}
export type Registration = { signal: AbortSignal; patch: boolean; options: Custom }
export type Command = Custom & { signal?: AbortSignal; homeLabel?: string; homeIcon?: Custom['icon'] }
export type Section = { id: string; title: string }
export const Commands = createContext<{
  items: Command[]; execute: (item: Command) => void; busy?: string
}>({ items: [], execute: () => {} })

export function coreSections(can: Can) {
  const create = can('sales.read') && can('sales.create') && can('people.read')
  return [
    ...(create ? [{ id: 'sales/new', title: tr('navigation.new_contract'), icon: FilePlus2 }] : []),
    ...(can('sales.read') ? [{ id: 'sales', title: tr('navigation.sales'), icon: FilePenLine }] : []),
    ...(can('people.read') ? [{ id: 'clients', title: tr('navigation.clients'), icon: ContactRound }] : []),
    ...(can('sales.investors') ? [{ id: 'investors', title: tr('navigation.investors'), icon: Wallet }] : []),
    ...(can('employees.read') ? [{ id: 'employees', title: tr('navigation.employees'), icon: UsersRound }] : []),
    { id: 'settings', title: tr('navigation.settings'), icon: Settings2 },
  ]
}

function defaults(sections: Section[], can: Can): Command[] {
  const commands: Command[] = []
  function add(id: string, label: string, alias?: string) {
    commands.push({ id, label, href: '#' + id, aliases: alias ? [alias] : [] })
  }
  for (const section of sections)
    add(section.id, section.title, section.id === 'sales/new' ? tr('search.sale_alias') : undefined)
  add('settings/plugins', tr('search.plugins'))
  const manage = can('people.read') && can('people.manage')
  if (manage) add('clients/new', tr('search.new_client'), tr('search.client_alias'))
  if (can('sales.read')) {
    add('sales/list?filter=overdue', tr('search.late'))
    add('sales/list?filter=mine', tr('search.mine'))
    add('sales/list?favorite=true', tr('search.favorites'))
    add('sales/list?filter=archive', tr('search.archive'))
    add('sales/list?filter=terminated', tr('search.closed'))
  }
  if (can('sales.investors')) {
    add('investors?section=investors', tr('search.investor_list'))
    add('investors?action=share', tr('search.share'), tr('search.share_alias'))
    if (manage) add('investors?action=new', tr('search.new_investor'), tr('search.investor_alias'))
    if (can('sales.cash')) {
      add('investors?section=budget', tr('search.budget'))
      for (const [code, title, alias] of cashActions()) add('investors?action=' + code, title, alias)
    }
  }
  for (const item of commands) {
    if (item.id === 'sales/new') Object.assign(item, { home: true, homeLabel: tr('overview.new_contract'), homeIcon: FilePenLine })
    if (item.id === 'clients/new') Object.assign(item, { home: true, homeLabel: tr('overview.new_client'), homeIcon: UserRoundPlus })
  }
  return commands
}

const modifiers = ['Ctrl','Alt','Shift','Meta']
function shortcut(value: string) {
  const parts = value.split('+').map(part => part.trim().toLowerCase())
  const key = parts.pop()
  const mods = modifiers.filter(m => parts.includes(m.toLowerCase()))
  if (!key || !/^[a-z0-9]$/.test(key) || mods.length !== parts.length || !mods.some(m => m !== 'Shift'))
    throw Error(tr('command.invalid'))
  return [...mods,key.toUpperCase()].join('+')
}

export function commandRegistry(module: string, permission: string, signal: AbortSignal) {
  const commands: Registration[] = []
  const list = () => defaults(coreSections(() => true), () => true)
    .map(({ id, label, aliases, home }) => ({ id, label, aliases, home: !!home }))
  function register(options: Custom): void
  function register(id: string, patch: Presentation): void
  function register(input: Custom | string, patch?: Presentation) {
    signal.throwIfAborted()
    const invalid = () => Error(tr('command.invalid'))
    const edit = typeof input === 'string'
    const options = edit ? patch : input
    if (!options || typeof options !== 'object') throw invalid()
    validateAction(options)
    const { label, aliases, home, order, icon, color, hidden } = options
    if ((aliases !== undefined && (!Array.isArray(aliases) || aliases.some(a => typeof a !== 'string' || !a.trim()))) ||
        (home !== undefined && typeof home !== 'boolean') ||
        (options.shortcut != null && typeof options.shortcut !== 'string')) throw invalid()
    const changes: Presentation = { label, home, order, icon, color, hidden,
      aliases: aliases?.slice(), shortcut: options.shortcut == null ? options.shortcut : shortcut(options.shortcut) }
    const id = edit ? input : module + ':' + input.id
    if (commands.some(c => c.options.id === id)) throw invalid()
    if (edit) {
      if (!list().some(c => c.id === input) || !Object.keys(options).length || Object.keys(options).some(k => !Object.hasOwn(changes,k))) throw invalid()
      commands.push({ patch: true, signal, options: { ...changes, id, label: label ?? '' } })
    } else {
      const { href, run, dialog } = input
      if (typeof input.id !== 'string' || !/^[a-z][a-z0-9_-]*$/.test(input.id) || !label ||
          [href,run,dialog].filter(v => v !== undefined).length !== 1 ||
          (href !== undefined && (typeof href !== 'string' || !/^#[a-z]/.test(href))) ||
          (run !== undefined && typeof run !== 'function') ||
          (dialog !== undefined && typeof dialog !== 'function')) throw invalid()
      const extra = input.permission ?? []
      commands.push({ patch: false, signal, options: { ...changes, id, label, href, run, dialog,
        permission: [permission, ...(Array.isArray(extra) ? extra : [extra])] } })
    }
  }
  return { commands, command: Object.freeze(Object.assign(register, { list })) }
}

export function resolveCommands(sections: Section[], plugins: Loaded[], can: Can) {
  const items = defaults(sections, can)
  for (const { commands } of plugins) {
    for (const { options, signal, patch } of commands ?? []) {
      if (signal.aborted) continue
      if (!patch) {
        if (allowed(options, undefined, can)) items.push({ ...options, signal })
        continue
      }
      const item = items.find(c => !c.signal && c.id === options.id)
      if (!item) continue
      if (options.hidden) item.hidden = true
      if (options.label) item.label = item.homeLabel = options.label
      if (options.aliases) item.aliases = [...(item.aliases ?? []), ...options.aliases]
      for (const key of ['icon','color','order','home','shortcut'] as const)
        if (options[key] !== undefined) Object.assign(item, { [key]: options[key] })
    }
  }
  const visible = items.filter(c => !c.hidden).sort((a,b) => (a.order ?? 0) - (b.order ?? 0))
  const used = new Set<string>()
  for (const item of visible) {
    if (!item.shortcut) continue
    if (used.has(item.shortcut)) item.shortcut = null
    else used.add(item.shortcut)
  }
  return visible
}

const normalize = (s: string) => s.toLowerCase().replaceAll('ё', 'е').trim()
export function matchCommands(commands: Command[], query: string) {
  const needle = normalize(query)
  const words = needle.split(/\s+/)
  return commands.filter(c => {
    const terms = normalize([c.label, c.homeLabel, ...c.aliases ?? []].join(' '))
    return words.every(word => terms.includes(word))
  }).sort((a,b) => (a.order ?? 0) - (b.order ?? 0) ||
    Number(normalize(b.label).startsWith(needle)) - Number(normalize(a.label).startsWith(needle)))
}

export function eventShortcut(e: KeyboardEvent) {
  if (e.defaultPrevented || e.repeat || e.isComposing || !(e.altKey || e.ctrlKey || e.metaKey) ||
      e.getModifierState('AltGraph') || !/^(Key[A-Z]|Digit[0-9])$/.test(e.code)) return
  const active = [e.ctrlKey,e.altKey,e.shiftKey,e.metaKey]
  return [...modifiers.filter((_,i) => active[i]), e.code.slice(-1)].join('+')
}
