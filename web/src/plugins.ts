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
  ui: { title: string; permission: string; settings?: Record<string, string> }
}
export type WidgetProps = { data?: unknown }
export type Slot = 'overview' | 'page'
type Cleanup = () => void
type Mode = 'before' | 'after' | 'wrap' | 'replace'
export type Layer = {
  route: string
  mode: Mode
  render: ComponentType<React.PropsWithChildren>
  order: number
}
type ExtensionContext = {
  api: typeof api
  page: (
    route: string,
    mode: Mode,
    render: Layer['render'],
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
  layers?: Layer[]
  plugin: Plugin
  views: Partial<Record<Slot, ComponentType<WidgetProps>>>
  error?: string
}
async function load(
  p: Plugin,
  cleanup: Set<() => void>,
  alive: () => boolean,
): Promise<Loaded> {
  const layers: Layer[] = []
  const views: Loaded['views'] = {}
  const controller = new AbortController()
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
          !/^[a-z][a-z0-9_-]*$/.test(route) ||
          !['before', 'after', 'wrap', 'replace'].includes(mode) ||
          !Number.isSafeInteger(order) ||
          typeof render !== 'function' ||
          layers.some((l) => l.route === route && l.mode === mode)
        )
          throw Error('Неверная или повторная регистрация страницы')
        layers.push({ route, mode, render, order })
      },
      register(slot, render) {
        if (
          !['overview', 'page'].includes(slot) ||
          views[slot] ||
          typeof render !== 'function'
        )
          throw Error('Неверная точка подключения')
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
            () => reject(Error('Истекло время запуска расширения')),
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
    if (!layers.length && !Object.keys(views).length)
      throw Error('Нет зарегистрированных компонентов')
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
    return { plugin: p, views, layers }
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
          items.map((p) => load(p, cleanup, () => active)),
        )
        if (active) {
          snapshot = list.some((entry) => entry.error) ? '' : current
          set({ list })
        }
      } catch (e) {
        if (active) {
          snapshot = ''
          reset()
          set({ list: [], error: message(e) })
        }
      } finally {
        if (active) timer = window.setTimeout(sync, 30000)
      }
    }
    void sync()
    return () => {
      active = false
      window.clearTimeout(timer)
      reset()
    }
  }, [revision])
  return state
}
