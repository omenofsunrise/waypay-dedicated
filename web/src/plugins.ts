import { documentTypeRegistry } from './documentTypes'
import { notificationClient } from './notifications'
import { themeRegistry } from './theme'
import { widgetRegistry, type Registration as WidgetRegistration } from './widgets'
import { commandRegistry, type Registration } from './commands'
import { searchRegistry, type SearchProvider } from './searchProviders'
import { menuRegistry, type MenuRegistration } from './contextMenus'
import { tr, installTerms, termRegistry } from './terms'
import { elements, type ElementDescriptor } from './elements'
import { DateInput } from './DateInput'
import { ListEnd } from './ListEnd'
import { useInfiniteList } from './InfiniteList'
import { entityClient } from './entities'
import { contributions, type Contributions } from './contributions'
import { Page } from './Parts'
import type { Contract } from './Sales'
import type { Person } from './Clients'
import * as React from 'react'
import { useEffect, useState, type ComponentType } from 'react'
import { api, message } from './api'

export type Plugin = {
  id: string
  version: string
  sha256: string
  hooks?: { point: string; order: number }[]
  enabled: boolean
  settings: Record<string, string>
  ui: { api: 1 | 2; rpc?: Record<string, string>; title: string; permission: string; settings?: Record<string, string> }
}
export type WidgetProps = { data?: unknown; can: (permission: string) => boolean }
export type Slot = 'overview' | 'page'
type Cleanup = () => void
type EditableTerm = { signed: string; total: number; value: string; onEdit: (value: string) => void }
type NavigationContext = { hash: string; current: string; mobile: boolean }
type ReverseAction = {
  id: string; amount: number; paidOn: string; closed: boolean; payment: boolean
  openDialog: () => void
}
export type Points = {
  'contract.terminate': Contract
  'contract.terminate.confirm': Contract
  'contract.favorite': Points['contract.card']
  'client.edit': Person
  'client.new_contract': Person
  'payment.submit': Contract
  'payment.reverse': ReverseAction
  'cash.reverse': ReverseAction
  'overview.balance': number
  'overview.limit': number
  'overview.overdue': number
  'overview.income': number
  'overview.expense': number
  'overview.new_contract': Points['overview.actions']
  'overview.new_client': Points['overview.actions']
  'overview.actions': { instance: string; version: string }
  'navigation.sidebar': NavigationContext
  'navigation.toolbar': NavigationContext
  'navigation.logout': NavigationContext
  [point: `navigation.item.${string}`]: NavigationContext & {
    id: string; href: string; active: boolean; title: string; Icon: import('lucide-react').LucideIcon
  }
  'settings.tabs': { hash: string; showPlugins: boolean }
  'finance.tabs': { section: string; select: (section: 'company' | 'investors' | 'budget') => void }
  'contract.tabs': { contract: Contract; panel: string; select: (panel: string) => void }
  'contract.field.signed': EditableTerm
  'contract.field.initial': EditableTerm
  'contract.field.initial_percent': EditableTerm

  'contract.card': import('./Contracts').Summary
  settings: { hash: string }
  sales: { hash: string }
  clients: { hash: string }
  plugins: { hash: string }
  'sidebar.items': { hash: string }
  contract: Contract
  'contract.actions': Contract
  'contract.summary': Contract
  'contract.goods': Contract
  'contract.payments': Contract
  'payment.fields': Contract
  'payment.history': { sale: Contract; payment: Contract['payments'][number] }
  [point: `payment.method.${string}`]: Contract
  [point: `client.field.${string}`]: Person | undefined
  [point: `contract.field.${string}`]: { signed: string; total: number }
  [point: `payment.field.${string}`]: Contract
  client: Person
  'client.actions': Person
  'client.fields': Person | undefined
  'contract.create.fields': { signed: string; total: number }
}
export type LayerProps<T = unknown> = React.PropsWithChildren<{
  data: T
  route: string
  element?: ElementDescriptor
  api: typeof api
  reload: () => void
  can: (permission: string) => boolean
  money: (amount: number) => string
  date: (value: string) => string
}>
type Mode = 'before' | 'after' | 'wrap' | 'replace'
export type Layer = {
  route: string
  mode: Mode
  render: ComponentType<LayerProps>
  tab?: string
  entry?: string
  patch?: import('./actions').ButtonPatch<unknown>
  column?: { table: string; label: string }
  order: number
}
export type ExtensionContext = Contributions & {
  notification: ReturnType<typeof notificationClient>['notification']
  documentType: ReturnType<typeof documentTypeRegistry>['documentType']
  theme: ReturnType<typeof themeRegistry>['theme']
  widget: ReturnType<typeof widgetRegistry>['widget']
  command: ReturnType<typeof commandRegistry>['command']
  searchProvider: ReturnType<typeof searchRegistry>['searchProvider']
  contextMenu: ReturnType<typeof menuRegistry>['contextMenu']
  terms: ReturnType<typeof termRegistry>['terms']
  t: typeof tr
  elements: typeof elements
  entity: ReturnType<typeof entityClient>
  apiVersion: 1 | 2
  call: <T = unknown>(module: string, method: string, body?: object, key?: string) => Promise<T>
  field: (name: string) => string
  DateInput: typeof DateInput
  ListEnd: typeof ListEnd
  useInfiniteList: typeof useInfiniteList
  Point: typeof Page
  http: <T = unknown>(path: string, body?: object, method?: string, key?: string) => Promise<T>
  rpc: <T = unknown>(method: string, body?: object, key?: string) => Promise<T>
  contractTab: (id: string, title: string, render: ComponentType<LayerProps<Contract>>, order?: number) => void
  api: typeof api
  page: <K extends string>(
    route: K,
    mode: Mode,
    render: ComponentType<LayerProps<K extends keyof Points ? Points[K] : unknown>>,
    order?: number,
  ) => void
  id: string
  version: string
  React: typeof React
  settings: Readonly<Record<string, string>>
  mount: HTMLElement
  emit: (name: string, detail?: unknown) => void
  on: (name: string, handle: (detail: unknown) => void) => Cleanup
  signal: AbortSignal
  register: (slot: Slot, render: ComponentType<WidgetProps>) => void
}
type Extension = {
  activate: (
    ctx: Readonly<ExtensionContext>,
  ) => void | Cleanup | Promise<void | Cleanup>
}
function mountedView(mount: HTMLElement) {
  return function MountedView() {
    return React.createElement('div', {
      ref: (node: HTMLDivElement | null) => {
        if (!node) return
        node.replaceChildren(mount)
        return () => mount.remove()
      },
    })
  }
}
export type Loaded = {
  menus?: MenuRegistration[]
  documentTypes?: ReturnType<typeof documentTypeRegistry>['documentTypes']
  themes?: ReturnType<typeof themeRegistry>['themes']
  widgets?: WidgetRegistration[]
  commands?: Registration[]
  providers?: SearchProvider[]
  terms?: ReturnType<typeof termRegistry>['layers']
  layers?: Layer[]
  plugin: Plugin
  views: Partial<Record<Slot, ComponentType<WidgetProps>>>
  error?: string
}
async function load(
  p: Plugin,
  registry: Plugin[],
  cleanup: Set<() => void>,
  alive: () => boolean,
): Promise<Loaded> {
  const registryTerms = termRegistry(p.id)
  const layers: Layer[] = []
  const views: Loaded['views'] = {}
  const controller = new AbortController()
  const { documentTypes, documentType } = documentTypeRegistry(p.id, controller.signal)
  const notices = notificationClient(p.id,p.sha256,controller.signal)
  const { themes, theme } = themeRegistry(controller.signal)
  const { widgets, widget } = widgetRegistry(p.id, p.ui.permission, controller.signal)
  const { commands, command } = commandRegistry(p.id, p.ui.permission, controller.signal)
  const { providers, searchProvider } = searchRegistry(p.id, p.ui.permission, controller.signal)
  const { menus, contextMenu } = menuRegistry(p.id, controller.signal)
  const abort = () => controller.abort()
  let timeout: number | undefined
  try {
    if (!p.enabled) return { plugin: p, views }
    const { js, css } = await api<{ js: string; css: string }>(
      '/workspace/plugins/' + p.id + '/' + p.sha256,
    )
    if (!alive()) return { plugin: p, views }
    const url = URL.createObjectURL(new Blob([js], { type: 'text/javascript' }))
    const mount = document.createElement('div')
    mount.className = 'extension-mount'
    mount.dataset.extension = p.id
    cleanup.add(abort)
    const context: ExtensionContext = {
      ...contributions(p.id, layers, controller.signal),
      elements,
      documentType,
      notification: notices.notification,
      theme,
      widget,
      command,
      contextMenu,
      searchProvider,
      terms: registryTerms.terms,
      t: tr,
      apiVersion: p.ui.api,
      entity: entityClient(p.id, controller.signal),
      field(name) {
        if (!/^[a-z][a-z0-9_-]*$/.test(name)) throw Error(tr('extension.field'))
        return 'wp:' + p.id + ':' + name
      },
      DateInput,
      ListEnd,
      useInfiniteList,
      Point: Page,
      http(path, body, method, key) {
        const prefix = '/workspace/http/' + p.id + '/'
        const url = new URL(prefix + path.slice(1), location.origin)
        if (!path.startsWith('/') || !url.pathname.startsWith(prefix) || controller.signal.aborted)
          return Promise.reject(Error(tr('extension.route')))
        return api(url.pathname + url.search, body, method, key)
      },
      rpc(method, body = {}, key) {
        return context.call(p.id, method, body, key)
      },
      call(module, method, body = {}, key) {
        const target = registry.find(item => item.id === module && item.enabled)
        if (!target?.ui.rpc || !Object.hasOwn(target.ui.rpc, method) || controller.signal.aborted)
          return Promise.reject(Error(tr('extension.method')))
        return api('/workspace/plugins/' + target.id + '/' + target.sha256 + '/rpc/' + method, body, 'POST', key)
      },
      contractTab(id, title, render, order = 0) {
        if (!/^[a-z][a-z0-9_-]*$/.test(id) || !title.trim())
          throw Error(tr('extension.tab'))
        context.page('contract.tab.' + p.id + '.' + id, 'after', render as Layer['render'], order)
        layers[layers.length - 1]!.tab = title
      },
      id: p.id,
      version: p.version,
      React,
      mount,
      signal: controller.signal,
      settings: Object.freeze({ ...p.settings }),
      emit(name, detail) {
        if (!controller.signal.aborted)
          window.dispatchEvent(new CustomEvent('waypay:' + name, { detail }))
      },
      on(name, handle) {
        const event = 'waypay:' + name
        const listener = (e: Event) => handle((e as CustomEvent).detail)
        window.addEventListener(event, listener, { signal: controller.signal })
        return () => window.removeEventListener(event, listener)
      },
      api,
      page(route, mode, render, order = 0) {
        if (
          !/^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)*$/.test(route) ||
          !['before', 'after', 'wrap', 'replace'].includes(mode) ||
          !Number.isSafeInteger(order) ||
          typeof render !== 'function' ||
          layers.some((l) => !l.entry && l.route === route && l.mode === mode)
        )
          throw Error(tr('extension.page'))
        layers.push({ route, mode, render: render as Layer['render'], order })
      },
      register(slot, render) {
        if (
          !['overview', 'page'].includes(slot) ||
          views[slot] ||
          typeof render !== 'function'
        )
          throw Error(tr('extension.registration'))
        views[slot] = render
      },
    }
    const activation = async () => {
      const entry: Extension = await import(url)
      if (!alive() || controller.signal.aborted) return
      const release = await entry.activate(Object.freeze(context))
      if (typeof release === 'function') {
        if (controller.signal.aborted) release()
        else
          controller.signal.addEventListener('abort', release, { once: true })
      }
    }
    try {
      await Promise.race([
        activation(),
        new Promise<never>((_, reject) => {
          timeout = window.setTimeout(
            () => reject(Error(tr('extension.timeout'))),
            8000,
          )
        }),
      ])
    } finally {
      window.clearTimeout(timeout)
      URL.revokeObjectURL(url)
    }
    if (!alive()) return { plugin: p, views: {} }
    if (!Object.keys(views).length && mount.hasChildNodes())
      views.overview = mountedView(mount)
    if (!documentTypes.length && !notices.used && !themes.length && !widgets.length && !commands.length && !providers.length && !menus.length && !registryTerms.layers.length && !layers.length && !Object.keys(views).length)
      throw Error(tr('extension.empty'))
    if (css) {
      const sheet = new CSSStyleSheet()
      sheet.replaceSync(css)
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
      cleanup.add(() => {
        document.adoptedStyleSheets = document.adoptedStyleSheets.filter(
          (s) => s !== sheet,
        )
      })
    }
    return { plugin: p, views, layers, documentTypes: documentTypes.slice(), themes: themes.slice(), widgets: widgets.slice(), commands: commands.slice(), providers: providers.slice(), menus: menus.slice(), terms: registryTerms.layers.slice() }
  } catch (e) {
    abort()
    return { plugin: p, views: {}, error: message(e) }
  }
}
export function useExtensions(revision: number) {
  const [state, set] = useState<{ list: Loaded[]; error?: string }>({
    list: [],
  })
  useEffect(() => {
    let active = true
    const cleanup = new Set<() => void>()
    let snapshot = ''
    let timer: number | undefined
    const reset = () => {
      for (const dispose of cleanup) {
        try {
          dispose()
        } catch {
          continue
        }
      }
      cleanup.clear()
    }
    async function sync() {
      try {
        const { items } = await api<{ items: Plugin[] }>('/workspace/plugins')
        if (!active) return
        const current = JSON.stringify(items)
        if (snapshot === current) return
        reset()
        const list = await Promise.all(
          items.map((p) => load(p, items, cleanup, () => active)),
        )
        if (active) {
          snapshot = list.some((entry) => entry.error) ? '' : current
          installTerms(list)
          set({ list })
        }
      } catch (e) {
        if (active) {
          snapshot = ''
          reset()
          installTerms([])
          set({ list: [], error: message(e) })
        }
      } finally {
        if (active) timer = window.setTimeout(sync, 30000)
      }
    }
    void sync()
    return () => {
      active = false
      installTerms([])
      window.clearTimeout(timer)
      reset()
    }
  }, [revision])
  return state
}
