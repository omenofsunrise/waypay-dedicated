import { useEffect, useEffectEvent, useRef, useState, type ReactNode, type PointerEvent } from 'react'
import { ArrowDown, ArrowUp, Check, Eye, EyeOff, GripVertical, RefreshCw, RotateCcw, Settings2, X } from 'lucide-react'
import { api, message } from './api'
import { Boundary, Wait } from './Parts'
import { useWorkspace } from './model'
import { tr } from './terms'
import { move, sizes, type Registration, type Widget, type Position, type Size } from './widgets'

export function ExtensionWidget({ source }: { source: Registration }) {
  const { can, revision } = useWorkspace()
  const { render: View, load, title } = source.custom!
  const [attempt, retry] = useState(0)
  const [state, set] = useState<{ data?: unknown; error?: string }>()
  const fetchData = useEffectEvent((signal: AbortSignal) => load!({ can, signal }))
  useEffect(() => {
    if (!load || source.signal.aborted) return
    const controller = new AbortController()
    const signal = AbortSignal.any([controller.signal,source.signal])
    async function read() {
      set(undefined)
      try {
        const data = await fetchData(signal)
        if (!signal.aborted) set({ data })
      } catch (e) {
        if (!signal.aborted) set({ error: message(e) })
      }
    }
    void read()
    return () => controller.abort()
  }, [source, load, revision, attempt])
  const refresh = () => retry(n => n + 1)
  return <section className="card padded custom-widget">
    <div className="line"><h2>{title}</h2>
      <button type="button" aria-label={tr('settings.refresh') + ' · ' + title} onClick={refresh}><RefreshCw /></button>
    </div>
    {load && (!state || state.error) ? <Wait error={state?.error} /> :
      <Boundary key={attempt}><View data={state?.data} can={can} refresh={refresh} /></Boundary>}
  </section>
}

type Edit = { from: number; over: number }
export function WidgetEditor({ items, saved, reset, close, commit }: {
  items: Widget[]; saved: Position[]; reset: Widget[]
  close: () => void; commit: (layout: Position[]) => void
}) {
  const [draft, set] = useState(items)
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  const [drag, mark] = useState<Edit>()
  const board = useRef<HTMLDivElement>(null)
  const [defaults, restore] = useState(false)
  function change(next: Widget[]) { restore(false); set(next) }
  function update(index: number, patch: Partial<Position>) {
    change(draft.map((w,i) => i === index ? {...w,...patch} : w))
  }
  async function save() {
    lock(true)
    fail('')
    const active = new Set(draft.map(w => w.id))
    const layout = defaults ? [] : [
      ...draft.map(({id,size,hidden}) => ({id,size,hidden})),
      ...saved.filter(w => !active.has(w.id)),
    ]
    try {
      await api('/workspace/dashboard', layout, 'PUT')
      commit(layout)
    } catch (e) { fail(message(e)); lock(false) }
  }
  function point(e: PointerEvent) {
    const node = document.elementFromPoint(e.clientX,e.clientY)?.closest<HTMLElement>('[data-tile]')
    return node && board.current?.contains(node) ? Number(node.dataset.tile) : -1
  }
  function controls(w: Widget, i: number): ReactNode {
    const label = (key: string) => tr(`widget.${key}`) + ' · ' + w.title
    return <article key={w.id} className={'edit-tile card size-' + w.size} data-tile={i}
      data-hidden={w.hidden} data-dragging={drag?.from === i} data-over={drag?.over === i}>
      <div className="widget-heading">
        <span className="widget-grip" title={label('drag')}
          onPointerDown={e => {
            if (busy || e.button !== 0 || !e.isPrimary) return
            e.currentTarget.setPointerCapture(e.pointerId)
            mark({from:i,over:i})
          }}
          onPointerMove={e => {
            if (!e.currentTarget.hasPointerCapture(e.pointerId)) return
            const over = point(e)
            if (over !== drag?.over) mark({from:i,over})
            const view = board.current?.closest('.workspace-content')
            if (view) {
              const bounds = view.getBoundingClientRect()
              if (e.clientY < bounds.top + 100) view.scrollBy(0,-18)
              if (e.clientY > bounds.bottom - 50) view.scrollBy(0,18)
            }
          }}
          onPointerUp={e => {
            if (!e.currentTarget.hasPointerCapture(e.pointerId)) return
            const to = point(e)
            mark(undefined)
            if (to >= 0 && to !== i) change(move(draft,i,to))
          }}
          onLostPointerCapture={() => mark(undefined)}><GripVertical /></span>
        <strong>{w.title}</strong>
      </div>
      <div className="widget-controls">
        <button disabled={busy || !i} aria-label={label('up')} onClick={() => change(move(draft,i,i-1))}><ArrowUp /></button>
        <button disabled={busy || i === draft.length-1} aria-label={label('down')} onClick={() => change(move(draft,i,i+1))}><ArrowDown /></button>
        <button disabled={busy} aria-label={label(w.hidden ? 'show' : 'hide')} onClick={() => update(i,{hidden:!w.hidden})}>
          {w.hidden ? <EyeOff /> : <Eye />}
        </button>
      </div>
      <select aria-label={label('size')} disabled={busy} value={w.size}
        onChange={e => update(i,{size:e.target.value as Size})}>
        {sizes.map(size => <option key={size} value={size}>{tr(`widget.${size}`)}</option>)}
      </select>
    </article>
  }
  return <section className="widget-editor">
    <div className="card widget-toolbar">
      <h2>{tr('widget.title')}</h2>
      <button disabled={busy} onClick={() => { set(reset); restore(true) }}><RotateCcw />{tr('widget.reset')}</button>
      <button disabled={busy} onClick={close}><X />{tr('widget.cancel')}</button>
      <button disabled={busy} className="primary" onClick={save}><Check />{tr('widget.save')}</button>
    </div>
    <p>{tr('widget.hint')}</p>
    {error && <p role="alert">{error}</p>}
    <div className="widget-grid" ref={board}>{draft.map(controls)}</div>
  </section>
}

export function Customize({ edit, disabled }: { edit: () => void; disabled: boolean }) {
  return <button className="widget-settings" type="button" disabled={disabled}
    onClick={edit} title={tr('widget.edit')} aria-label={tr('widget.edit')}><Settings2 /></button>
}
