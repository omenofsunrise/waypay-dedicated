import type { ComponentType } from 'react'
import type { ListPage } from './InfiniteList'
import type { Loaded } from './plugins'
import { tr } from './terms'

type Request = { query: string; offset: number; limit: number; signal: AbortSignal }
type Hit = { id: string; title?: string; subtitle?: string; priority?: number; href?: string }
type Options<T extends Hit> = {
  id: string
  label: string
  priority?: number
  permission?: string | string[]
  search: (request: Request) => Promise<ListPage<T>>
  render?: ComponentType<{ item: T; query: string }>
  href?: (item: T) => string
}
export type SearchProvider = Options<Hit> & {
  key: string; module: string; permissions: string[]; signal: AbortSignal; generation: number
}
let generation = 0

export function searchRegistry(module: string, permission: string, signal: AbortSignal) {
  const providers: SearchProvider[] = []
  function searchProvider<T extends Hit>(options: Options<T>) {
    signal.throwIfAborted()
    const { id, label, priority = 0, search, render, href } = options
    const extra = options.permission ?? []
    const permissions = [permission, ...Array.isArray(extra) ? extra : [extra]]
    if (typeof id !== 'string' || !/^[a-z][a-z0-9_-]{0,47}$/.test(id) || providers.some(p => p.id === id) ||
        typeof label !== 'string' || !label.trim() || !Number.isSafeInteger(priority) ||
        permissions.some(p => typeof p !== 'string' || !p.trim()) || typeof search !== 'function' ||
        (render !== undefined && typeof render !== 'function') || (href !== undefined && typeof href !== 'function'))
      throw Error(tr('search.invalid_provider'))
    providers.push({ id, label, priority, search, render, href, module, permissions, signal,
      generation: ++generation, key: 'extension:' + module + ':' + id } as SearchProvider)
  }
  return { providers, searchProvider }
}

type Can = (key: string) => boolean
export function availableSearch(plugins: Loaded[], can: Can) {
  return plugins.flatMap(p => p.providers ?? [])
    .filter(p => !p.signal.aborted && p.permissions.every(can))
    .sort((a,b) => (b.priority ?? 0) - (a.priority ?? 0) || a.key.localeCompare(b.key))
}

export type ResultItem = { id: string; item: Hit; href: string }

export async function searchPage(provider: SearchProvider, request: Request, can: Can): Promise<ListPage<ResultItem>> {
  const signal = AbortSignal.any([provider.signal, request.signal])
  signal.throwIfAborted()
  if (!provider.permissions.every(can)) throw Error(tr('error.forbidden'))
  const page = await provider.search({ ...request, signal })
  signal.throwIfAborted()
  const invalid = () => Error(tr('search.invalid_results'))
  if (!Array.isArray(page?.items) || !Number.isSafeInteger(page.total) || page.total < 0 ||
      page.items.length > request.limit || (page.items.length && request.offset + page.items.length > page.total))
    throw invalid()
  return { total: page.total, items: page.items.map(item => {
    if (!item || typeof item.id !== 'string' || !item.id.trim() || !Number.isFinite(item.priority ?? 0) ||
        (item.title !== undefined && typeof item.title !== 'string') ||
        (item.subtitle !== undefined && typeof item.subtitle !== 'string')) throw invalid()
    const href = provider.href ? provider.href(item) : item.href ??
      '#module/' + provider.module + '?record=' + encodeURIComponent(item.id)
    if (typeof href !== 'string' || !/^#[a-z]/.test(href)) throw invalid()
    return { id: item.id, item, href }
  }) }
}
