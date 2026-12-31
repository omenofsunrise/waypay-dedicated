import { useLayoutEffect, useRef, useState } from 'react'
import { ChevronRight } from 'lucide-react'
import { actionIcon, actionStyle, allowed, confirmed } from './actions'
import { api, date, message, money } from './api'
import { ClientCommands } from './ClientMenu'
import type { MenuNode, MenuTargets } from './contextMenus'
import { useWorkspace } from './model'
import { tr } from './terms'
import './client-list.css'

export type Position = { id: string; x: number; y: number }

export function ContextMenu({ position, nodes, title, data, client, profile, close }: {
  position: Position; nodes: MenuNode[]; title: string; data: unknown
  client?: MenuTargets['client']; profile: boolean; close: () => void
}) {
  const { can, reload } = useWorkspace()
  const ref = useRef<HTMLDialogElement>(null)
  const [confirm, ask] = useState(false)
  const [busy, wait] = useState(false)
  const [error, fail] = useState('')
  const { x, y } = position
  useLayoutEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    dialog.focus({ preventScroll: true })
    return () => dialog.close()
  }, [])
  // Percentages track the dialog's current size as submenus expand.
  const transform = confirm ? undefined : 'translate(' +
    'clamp(8px, ' + x + 'px, 100vw - 100% - 8px), ' +
    'clamp(8px, ' + y + 'px, 100dvh - 100% - 8px))'

  async function run(node: MenuNode) {
    const { item, signal, target } = node
    if (busy || signal.aborted || !('run' in item)) return
    try {
      if (!allowed(item,data,can) || !confirmed(item,data) || signal.aborted) return
      fail('')
      wait(true)
      await item.run({ data, route: target + '.menu', api, date, money, can, reload })
      if (!signal.aborted) {
        close()
        reload()
      }
    } catch (e) { fail(message(e)) }
    finally { wait(false) }
  }
  function commands(items: MenuNode[]) {
    return items.map(node => {
      const { item, children } = node
      const key = node.module + ':' + item.id
      if ('type' in item) return <hr key={key} />
      const label = <>{actionIcon(item.icon)}<span>{item.label}</span></>
      const style = actionStyle(item.color)
      return children
        ? <details key={key}><summary style={style}>{label}<ChevronRight aria-hidden="true" /></summary>
            <div>{commands(children)}</div></details>
        : <button key={key} type="button" disabled={busy} style={style} onClick={() => run(node)}>{label}</button>
    })
  }
  const extras = nodes.length > 0 && <div className="menu-commands">
    {client && <hr />}
    {commands(nodes)}
    {busy && <small role="status">{tr('extension.running')}</small>}
    {error && <small role="alert">{error}</small>}
  </div>
  return <dialog ref={ref} style={{ transform }} className={confirm ? 'client-confirm' : 'client-menu'} aria-label={title}
    onContextMenu={e => e.stopPropagation()}
    onCancel={e => { e.preventDefault(); if (!busy) close() }}
    onClick={e => { e.stopPropagation(); if (!busy && e.target === e.currentTarget) close() }}>
    {client
      ? <ClientCommands p={client} profile={profile} close={close} confirm={confirm} ask={ask} busy={busy} wait={wait}>
          {extras}
        </ClientCommands>
      : <div><strong>{title}</strong>{extras}</div>}
  </dialog>
}
