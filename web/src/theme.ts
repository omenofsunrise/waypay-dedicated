import { periods, type Period } from './dayPeriod'
import { useLayoutEffect, useMemo, useSyncExternalStore } from 'react'
import type { Loaded } from './plugins'
import { tr } from './terms'

type Mode = 'light' | 'dark' | 'system'
const colors = {
  accent:'accent', hero:'hero', deep:'deep', soft:'soft', onAccent:'on-accent',
  background:'background', surface:'surface', paper:'paper', ink:'ink',
  text:'text', muted:'muted', line:'line', edge:'edge', danger:'danger',
  success:'success', warning:'warning',
} as const
const groups = {
  colors,
  buttons:{ background:'button-bg', text:'button-text', hover:'button-hover', primary:'primary-bg',
    primaryText:'primary-text', primaryHover:'primary-hover', radius:'button-radius', padding:'button-padding' },
  cards:{ background:'card-bg', border:'card-border', radius:'card-radius', padding:'card-padding' },
  tables:{ background:'table-bg', header:'table-header', headerText:'table-heading', text:'table-text',
    border:'table-border', hover:'table-hover', padding:'table-padding' },
}
type Group<T> = { [K in keyof T]?: K extends 'radius' | 'padding' ? number : string }
type Theme = { [K in keyof typeof groups]?: Group<typeof groups[K]> } & {
  mode?: Mode; font?: string; headingFont?: string; radius?: number; spacing?: number
  name?: string; logo?: string; banner?: string | Partial<Record<Period,string>>
}
type Palette = Omit<Theme,'mode'>
type Scope = Theme & { light?: Palette; dark?: Palette }
type Options = Scope & { sections?: Record<string,Scope> }
type Layer = { banner?: Partial<Record<Period,string>>; variant?: 'light' | 'dark'; section: string; vars: Record<string,string>; mode?: Mode; name?: string; logo?: string }
function invalid(): never { throw Error(tr('theme.invalid')) }
function entries(value: unknown) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) invalid()
  return Object.entries(value)
}
function pixels(value: unknown, min: number) {
  if (typeof value !== 'number' || !Number.isInteger(value) || value < min || value > 48) invalid()
  return value + 'px'
}
function imageURL(v: unknown) {
  if (typeof v === 'string' && v.length <= 350000 &&
      /^data:image\/(?:png|webp|jpeg|svg\+xml);base64,[a-z0-9+/]+={0,2}$/i.test(v)) return v
  return invalid()
}
function parse(section: string, value: unknown): Layer {
  const vars: Record<string,string> = {}
  const layer: Layer = { section, vars }
  for (const [key,v] of entries(value)) {
    if (key === 'mode' && (v === 'dark' || v === 'light' || v === 'system')) layer.mode = v
    else if (key === 'name' && typeof v === 'string' && v.trim() && v.length <= 64) layer.name = v.trim()
    else if (key === 'logo') layer.logo = imageURL(v)
    else if (key === 'banner') {
      const images: Partial<Record<Period,string>> = {}
      if (typeof v === 'string') {
        for (const period of periods) images[period] = imageURL(v)
      } else {
        for (const [period,url] of entries(v)) {
          if (!periods.includes(period as Period)) invalid()
          images[period as Period] = imageURL(url)
        }
      }
      layer.banner = images
    }
    else if ((key === 'font' || key === 'headingFont') && typeof v === 'string' &&
      /^[\p{L}\d _-]+(?:,[\p{L}\d _-]+)*$/u.test(v) && v.trim() && v.length <= 160)
      vars[key === 'font' ? '--font' : '--heading-font'] = v
    else if (key === 'radius') vars['--radius'] = pixels(v,0)
    else if (key === 'spacing') vars['--pad'] = pixels(v,4)
    else if (Object.hasOwn(groups,key)) {
      const fields: Record<string,string> = groups[key as keyof typeof groups]
      for (const [field,input] of entries(v)) {
        if (!Object.hasOwn(fields,field)) invalid()
        const prop = '--' + fields[field]
        if (field === 'radius' || field === 'padding') vars[prop] = pixels(input,field === 'radius' ? 0 : 2)
        else if (typeof input === 'string' && /^#(?:[\da-f]{3}|[\da-f]{6}|[\da-f]{8})$/i.test(input)) vars[prop] = input
        else invalid()
      }
    } else invalid()
  }
  return layer
}

function scope(section: string, value: Scope) {
  entries(value)
  const { light, dark, ...base } = value
  const layers = [parse(section,base)]
  for (const variant of ['light','dark'] as const) {
    const input = variant === 'light' ? light : dark
    if (input === undefined) continue
    const layer = parse(section,input)
    if (layer.mode) invalid()
    layers.push({ ...layer,variant })
  }
  return layers
}

export function themeRegistry(signal: AbortSignal) {
  const themes: Layer[] = []
  function theme(options: Options) {
    signal.throwIfAborted()
    entries(options)
    const { sections = {}, ...base } = options
    const next = scope('',base)
    for (const [section,value] of entries(sections)) {
      if (!/^(overview|clients|sales(?:\/new)?|employees|investors|settings|module\/[a-z][a-z0-9_.-]*)$/.test(section)) invalid()
      next.push(...scope(section,value))
    }
    themes.push(...next)
  }
  return { themes, theme }
}

export function resolveTheme(list: Loaded[], section: string, preference?: Mode, dark = false) {
  const layers = list.flatMap(p => p.themes ?? [])
  const scopes = section === 'sales/new' ? ['','sales',section] : ['',section]
  const active = scopes.flatMap(scope => layers.filter(l => l.section === scope))
  const mode = preference ?? active.slice().reverse().find(l => l.mode)?.mode ?? 'light'
  const result: Layer = { section, vars:{}, mode: mode === 'system' ? (dark ? 'dark' : 'light') : mode }
  for (const layer of active) {
    if (layer.variant && layer.variant !== result.mode) continue
    Object.assign(result.vars,layer.vars)
    if (layer.name) result.name = layer.name
    if (layer.banner) result.banner = {...result.banner,...layer.banner}
    if (layer.logo) result.logo = layer.logo
  }
  return result
}

const systemTheme = () => window.matchMedia('(prefers-color-scheme: dark)')
function subscribe(update: () => void) {
  const media = systemTheme()
  media.addEventListener('change',update)
  return () => media.removeEventListener('change',update)
}

export function useTheme(list: Loaded[], section: string, preference?: Mode) {
  const dark = useSyncExternalStore(subscribe,() => systemTheme().matches,() => false)
  const theme = useMemo(() => resolveTheme(list,section,preference,dark),[list,section,preference,dark])
  useLayoutEffect(() => {
    const root = document.documentElement
    const old = root.dataset.theme
    const title = document.title
    const icon = document.querySelector<HTMLLinkElement>('link[rel=icon]')
    const href = icon?.href
    root.dataset.theme = theme.mode
    if (theme.name) document.title = theme.name
    if (icon && theme.logo) icon.href = theme.logo
    const previous = Object.entries(theme.vars).map(([key,value]) => {
      const before = root.style.getPropertyValue(key)
      root.style.setProperty(key,value)
      return [key,before] as const
    })
    return () => {
      if (old === undefined) delete root.dataset.theme
      else root.dataset.theme = old
      if (theme.name) document.title = title
      if (icon && theme.logo && href) icon.href = href
      for (const [key,value] of previous) root.style.setProperty(key,value)
    }
  },[theme])
  return theme
}
