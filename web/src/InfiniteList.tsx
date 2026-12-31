import { ListEnd } from './ListEnd'
import { useCallback, useEffect, useEffectEvent, useState } from 'react'
import { api, message } from './api'

type Batch = { offset: number; limit: number }
export type ListPage<T> = { items: T[]; total: number }
type Result = ListPage<unknown>
type Source<P> = (batch: Batch, signal: AbortSignal) => Promise<P>
type State<P> = {
  key: string | null
  revision: number
  data?: P
  offset: number
  loading: boolean
  error?: string
  end?: boolean
}

export function useInfiniteList<P extends Result>(
  key: string | null, revision: number, load: Source<P>, limit = 30, initial?: P,
) {
  const [state, set] = useState<State<P>>(() => ({
    key, revision, data: initial, offset: initial?.items.length ?? 0,
    loading: !initial, end: initial && initial.items.length >= initial.total,
  }))
  if (state.key !== key || state.revision !== revision) {
    // Keep the existing rows in place during refresh, never across different filters.
    set({ key, revision, offset: 0, loading: true, data: state.key === key ? state.data : undefined })
  }
  const { offset, loading, data, error } = state
  const fetchBatch = useEffectEvent(load)
  const depth = data?.items.length ?? 0
  useEffect(() => {
    if (!key || !loading) return
    const controller = new AbortController()
    let active = true
    async function read() {
      let cursor = offset
      const items = offset ? [...(data?.items ?? [])] : []
      const seen = new Set(items.map(identity))
      do {
        const part = await fetchBatch({ offset: cursor, limit }, controller.signal)
        if (!active) return
        for (const row of part.items) {
          const id = identity(row)
          if (!seen.has(id)) items.push(row)
          seen.add(id)
        }
        cursor += part.items.length
        const end = cursor >= part.total || !part.items.length
        if (end || cursor >= depth) {
          set({ key, revision, data: { ...part, items }, offset: cursor, loading: false, end })
          return
        }
      } while (active)
    }
    read().catch(e => {
      if (active) set(previous => ({ ...previous, loading: false, error: message(e) }))
    })
    return () => { active = false; controller.abort() }
  }, [key, revision, loading, offset, limit, data, depth])
  const next = useCallback(() => {
    set(previous => previous.loading || previous.end ? previous :
      { ...previous, loading: true, error: undefined })
  }, [])
  const more = key && !state.end ? <ListEnd loading={loading} error={error} next={next} /> : null
  return { data, error, loading, more }
}

function identity(row: unknown) {
  const item = row as { id?: string; membership_id?: string }
  return item?.id ?? item?.membership_id ?? row
}

export function usePagedApi<P extends Result>(path: string | null, revision: number, limit = 30, initial?: P) {
  return useInfiniteList<P>(path, revision, batch => api<P>(
    path + (path?.includes('?') ? '&' : '?') + new URLSearchParams({
      offset: String(batch.offset), limit: String(batch.limit),
    }),
  ), limit, initial)
}
