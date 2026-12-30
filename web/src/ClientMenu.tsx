import { useLayoutEffect, useRef, useState } from 'react'
import { Archive, ArchiveRestore, Ban, CircleCheck, Trash2 } from 'lucide-react'
import type { Person } from './Clients'
import { api, message, useData } from './api'
import { useWorkspace } from './model'

export type Target = { p: Person; x: number; y: number }

export function ClientMenu({ p, x, y, profile, close }: Target & { profile: boolean; close: () => void }) {
  const { reload } = useWorkspace()
  const ref = useRef<HTMLDialogElement>(null)
  const path = '/clients/' + p.id + '/actions'
  const { data, error } = useData<{ can_delete: boolean }>(path)
  const [confirm, ask] = useState(false)
  const [busy, wait] = useState(false)
  const [failure, fail] = useState('')
  const marked = p.client === 'blacklisted'
  const archived = p.archived || p.client === 'archived'

  useLayoutEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    dialog.focus({ preventScroll: true })
    return () => dialog.close()
  }, [])
  useLayoutEffect(() => {
    const dialog = ref.current!
    function position() {
      dialog.style.left = confirm ? '' : Math.max(8, Math.min(x, innerWidth - dialog.offsetWidth - 8)) + 'px'
      dialog.style.top = confirm ? '' : Math.max(8, Math.min(y, innerHeight - dialog.offsetHeight - 8)) + 'px'
    }
    const observer = new ResizeObserver(position)
    observer.observe(dialog)
    position()
    window.addEventListener('resize', position)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', position)
    }
  }, [x, y, confirm])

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

  return <dialog ref={ref} className={confirm ? 'client-confirm' : 'client-menu'}
    aria-label={'Действия с клиентом ' + p.full_name}
    onCancel={e => { e.preventDefault(); if (!busy) close() }}
    onClick={e => { if (!busy && e.target === e.currentTarget) close() }}>
    {confirm ? <div>
      <h2>Удалить клиента?</h2>
      <p>Карточка «{p.full_name}» и контакты будут удалены без возможности восстановления.</p>
      <div className="actions">
        <button disabled={busy} onClick={close}>Отмена</button>
        <button disabled={busy} className="danger" onClick={() => apply('delete')}>Удалить</button>
      </div>
    </div> : <div>
      <strong>{p.full_name}</strong>
      {archived ? <button disabled={busy} onClick={() => apply('restore')}>
        <ArchiveRestore /> Вернуть из архива
      </button> : <button disabled={busy} onClick={() => apply(marked ? 'unblacklist' : 'blacklist')}>
        {marked ? <CircleCheck /> : <Ban />}
        {marked ? 'Убрать из чёрного списка' : 'Добавить в чёрный список'}
      </button>}
      {data?.can_delete ? <button className="client-delete" disabled={busy} onClick={() => ask(true)}>
        <Trash2 /> Удалить
      </button> : data ? !archived &&
        <button disabled={busy} onClick={() => apply('archive')}><Archive /> В архив</button>
        : !error && <small>Проверяем связи…</small>}
    </div>}
    {(failure || error) && <p role="alert">{failure || error}</p>}
  </dialog>
}
