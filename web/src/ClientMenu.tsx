import { tr } from './terms'
import { Ui } from './Parts'
import { useState, type ReactNode } from 'react'
import { Archive, ArchiveRestore, Ban, CircleCheck, Trash2 } from 'lucide-react'
import type { Person } from './Clients'
import { api, message, useData } from './api'
import { useWorkspace } from './model'

export function ClientCommands({ p, profile, close, confirm, ask, busy, wait, children }: {
  p: Person; profile: boolean; close: () => void; confirm: boolean
  ask: (value: boolean) => void; busy: boolean; wait: (value: boolean) => void; children: ReactNode
}) {
  const { reload } = useWorkspace()
  const path = '/clients/' + p.id + '/actions'
  const { data, error } = useData<{ can_delete: boolean }>(path)
  const [failure, fail] = useState('')
  const marked = p.client === 'blacklisted'
  const archived = p.archived || p.client === 'archived'

  async function apply(action: string) {
    if (busy) return
    wait(true)
    fail('')
    try {
      await api(path, { action, revision: p.revision })
      if (profile && action === 'delete') location.hash = 'clients'
      close()
      reload()
    } catch (err) {
      fail(message(err))
      wait(false)
    }
  }

  return <>
    {confirm ? <div>
      <h2>{tr('client.menu.delete_title')}</h2>
      <p>{tr('client.menu.delete_message', { name: p.full_name })}</p>
      <div className="actions">
        <Ui id="client.delete.cancel" data={p}><button disabled={busy} onClick={close}>{tr('client.menu.cancel')}</button></Ui>
        <Ui id="client.delete.confirm" data={p}><button disabled={busy} className="danger" onClick={() => apply('delete')}>{tr('client.menu.delete')}</button></Ui>
      </div>
    </div> : <Ui id="client.menu" data={p}><div>
      <strong>{p.full_name}</strong>
      {archived ? <Ui id="client.restore" data={p}><button disabled={busy} onClick={() => apply('restore')}>
        <ArchiveRestore /> {tr('client.menu.restore')}
      </button></Ui> : <Ui id="client.blacklist" data={p}><button disabled={busy} onClick={() => apply(marked ? 'unblacklist' : 'blacklist')}>
        {marked ? <CircleCheck /> : <Ban />}
        {marked ? tr('client.menu.unblacklist') : tr('client.menu.blacklist')}
      </button></Ui>}
      {data?.can_delete ? <Ui id="client.delete" data={p}><button className="client-delete" disabled={busy} onClick={() => ask(true)}>
        <Trash2 /> {tr('client.menu.delete')}
      </button></Ui> : data ? !archived &&
        <Ui id="client.archive" data={p}><button disabled={busy} onClick={() => apply('archive')}><Archive /> {tr('client.menu.archive')}</button></Ui>
        : !error && <small>{tr('client.menu.loading')}</small>}
      {children}
    </div></Ui>}
    {(failure || error) && <p role="alert">{failure || error}</p>}
  </>
}
