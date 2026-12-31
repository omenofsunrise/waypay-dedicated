import { tr } from './terms'
import { api } from './api'

type Values = Record<string, string>
export type EntityRecord<T extends Values = Values> = {
  id: string
  revision: number
  actor: string
  updated: string
  values: T
  state: string
}
type Query = { search?: string; id?: string; state?: string; limit?: number; offset?: number }
type Results<T extends Values> = {
  items: EntityRecord<T>[]
  total: number
  counts: Record<string, number>
}

export function entityClient(module: string, signal: AbortSignal) {
  return function entity<T extends Values = Values>(name: string) {
    if (!/^[a-z][a-z0-9_-]{0,47}$/.test(name)) throw Error(tr('extension.entity'))
    const path = '/workspace/entities/' + module + '/' + name
    return {
      async list(query: Query = {}, request?: AbortSignal) {
        signal.throwIfAborted()
        const params = new URLSearchParams()
        for (const [key, value] of Object.entries(query))
          if (value !== undefined) params.set(key, String(value))
        return api<Results<T>>(path + '?' + params, undefined, 'GET', undefined,
          request ? AbortSignal.any([signal, request]) : signal)
      },
      async create(values: T, state = '') {
        signal.throwIfAborted()
        return api<EntityRecord<T>>(path, { values, state })
      },
      async update(record: EntityRecord<T>, values = record.values, state = record.state) {
        signal.throwIfAborted()
        return api<EntityRecord<T>>(path, { id: record.id, revision: record.revision, values, state }, 'PUT')
      },
    }
  }
}
