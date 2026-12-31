import { api } from './api'
import { tr } from './terms'

type Action = { label: string; href?: string; command?: string }
type Content = { title: string; message?: string; href?: string; actions?: Action[] }
type Delivery = Content & { key?: string; at?: string | Date; employees?: string[]; roles?: string[] }
export type Notice = Content & { id: string; module: string; at: string; unread: boolean }
export const inboxPath = '/workspace/notifications'
export const changed = new EventTarget()

export function notificationClient(id: string, sha: string, signal: AbortSignal) {
  let used = false
  async function notification(input: Delivery) {
    signal.throwIfAborted()
    const { at, key = crypto.randomUUID(), ...rest } = input
    if (at !== undefined && (!(typeof at === 'string' || at instanceof Date) || !Number.isFinite(new Date(at).getTime())))
      throw Error(tr('notice.invalid'))
    used = true
    await api('/workspace/plugins/' + id + '/' + sha + '/notifications',
      { ...rest, key, at: at === undefined ? undefined : new Date(at).toISOString() }, 'POST', undefined, signal)
    changed.dispatchEvent(new Event('refresh'))
  }
  return { notification, get used() { return used } }
}
