import { serverMessages } from './serverMessages'
import { tr, locale } from './terms'
import { useEffect, useState } from 'react'

const meta = document.querySelector<HTMLMetaElement>('meta[name=waypay]')
export const instance = meta?.dataset.instance || ''
export const platform = meta?.dataset.platform || ''
export const version = meta?.dataset.version || 'dev'
let token = meta?.content || ''
const channel = meta?.dataset.channel || ''
let port: MessagePort | undefined, expiry: number | undefined
function watch() {
  window.clearTimeout(expiry)
  if (!token) return
  try {
    const part = token.split('.')[1]!
    const { exp } = JSON.parse(
      atob(part.replaceAll('-', '+').replaceAll('_', '/')),
    )
    expiry = window.setTimeout(end, Math.max(0, exp * 1000 - Date.now()))
  } catch {
    expiry = window.setTimeout(end, 300000)
  }
}
function attach(event: MessageEvent) {
  if (
    !token ||
    channel.length !== 36 ||
    event.data?.type !== 'waypay:channel' ||
    event.data.challenge !== channel.slice(0, 18) ||
    !event.ports[0]
  )
    return
  if (platform && event.origin !== new URL(platform).origin) return
  port?.close()
  port = event.ports[0]
  port.onmessage = (e) => {
    if (e.data?.type === 'grant' && typeof e.data.token === 'string') {
      token = e.data.token
      watch()
    }
    if (e.data?.type === 'end') end()
  }
  port.postMessage({ type: 'ready', channel })
}
if (channel) {
  window.addEventListener('message', attach)
  window.setTimeout(() => window.removeEventListener('message', attach), 15000)
}
window.addEventListener('pagehide', end)
watch()
meta?.removeAttribute('content')
meta?.removeAttribute('data-channel')
meta?.remove()
if (token) history.replaceState(null, '', '/' + location.hash)
export function connected() {
  return Boolean(token)
}
export function start(value: string) {
  window.removeEventListener('message', attach)
  port?.postMessage({ type: 'end' })
  port?.close()
  port = undefined
  token = value.trim()
  watch()
  window.dispatchEvent(new Event('session'))
}
export function end() {
  start('')
}
export type User = {
  owner: boolean
  user_id: string
  roles: string[] | null
  permissions: string[] | null
}
export const message = (e: unknown) =>
  e instanceof Error ? e.message : tr('error.retry')
const serverKeys = new Map<string,string>(Object.entries(serverMessages).map(([key,text]) => [text,key]))

export async function api<T = void>(
  path: string,
  body?: object,
  method = body ? 'POST' : 'GET',
  key?: string,
  signal?: AbortSignal,
): Promise<T> {
  if (
    !path.startsWith('/') ||
    new URL(path, location.origin).origin !== location.origin
  )
    throw Error(tr('error.address'))
  const headers = new Headers({ Authorization: 'Bearer ' + token })
  if (body && !(body instanceof FormData))
    headers.set('Content-Type', 'application/json')
  if (key) headers.set('Idempotency-Key', key)
  const sent = token
  const response = await fetch(path, {
    headers,
    method,
    body: body instanceof FormData ? body : JSON.stringify(body),
    redirect: 'error',
    cache: 'no-store',
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(15000)]) : AbortSignal.timeout(15000),
  })
  if (response.status === 401 && sent === token) end()
  if (!response.ok) {
    const issue = await response.json().catch(() => ({}))
    if (response.status === 403)
      throw Error(tr('error.forbidden'))
    if (response.status === 404) throw Error(tr('error.not_found'))
    if (issue.error?.includes('already exists'))
      throw Error(tr('error.duplicate'))
    throw Error(
      issue.error && /[а-яё]/i.test(issue.error)
        ? tr(serverKeys.get(issue.error) ?? issue.error)
        : tr('error.request'),
    )
  }
  if (response.status === 204) return undefined as T
  if (response.headers.get('Content-Disposition')?.startsWith('attachment'))
    return (await response.blob()) as T
  if (response.headers.get('Content-Type')?.startsWith('text/plain'))
    return (await response.text()) as T
  return response.json()
}
export function useData<T>(path: string | null, revision: number | string = 0) {
  const [state, set] = useState<{ path: string; data?: T; error?: string }>()
  useEffect(() => {
    if (!path) return
    let active = true
    api<T>(path)
      .then((data) => {
        if (active) set({ path, data })
      })
      .catch((e) => {
        if (active) set({ path, error: message(e) })
      })
    return () => {
      active = false
    }
  }, [path, revision])
  return state?.path === path ? state : { data: undefined, error: undefined }
}
export const date = (v?: string | null) =>
  v ? new Date(v).toLocaleDateString(locale, { timeZone: 'UTC' }) : '—'
export const money = (n: number | string) =>
  new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'RUB',
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  }).format(Number(n) / 100)
export const field = (d: FormData, name: string) =>
  String(d.get(name) || '').trim()

export const terminationDate = (value: string) =>
  new Date(value).toLocaleDateString(locale, { timeZone: 'Europe/Moscow' })
