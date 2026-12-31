import { useContext, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Bell, Check, CheckCheck, X } from 'lucide-react'
import { createPortal } from 'react-dom'
import { api, message } from './api'
import { useWorkspace } from './model'
import { Commands } from './commands'
import { Ui } from './Parts'
import { locale, tr } from './terms'
import { usePagedApi, type ListPage } from './InfiniteList'
import { changed, inboxPath, type Notice } from './notifications'
import './notifications.css'

type Inbox = ListPage<Notice> & { unread: number }

export function NotificationCenter() {
  const { plugins, can } = useWorkspace()
  const commands = useContext(Commands)
  const panel = useRef<HTMLDialogElement>(null)
  const [opened, show] = useState(false)
  const [revision, refresh] = useState(0)
  const [count, setCount] = useState(0)
  const [toast, announce] = useState<Notice>()
  const [error, fail] = useState('')
  const [busy, lock] = useState(false)
  const history = usePagedApi<Inbox>(opened ? inboxPath : null,revision)
  const last = useRef<Pick<Inbox,'total'|'unread'> & { id: string } | undefined>(undefined)
  useLayoutEffect(() => {
    if (opened) panel.current?.showModal()
  },[opened])
  useEffect(() => {
    let timer: number
    let current: AbortController | undefined
    async function sync() {
      window.clearTimeout(timer)
      current?.abort()
      if (document.hidden) return
      const request = new AbortController()
      current = request
      try {
        const data = await api<Inbox>(inboxPath + '?limit=1',undefined,'GET',undefined,request.signal)
        if (request.signal.aborted) return
        const first = data.items[0]
        const id = first?.id ?? ''
        const fresh = last.current?.id !== id
        if (fresh && first?.unread && !panel.current?.open &&
            (last.current !== undefined || Date.now()-Date.parse(first.at)<20000)) announce(first)
        else announce(old => old?.id === id && first?.unread ? old : undefined)
        if (panel.current?.open && (fresh || last.current?.unread !== data.unread || last.current?.total !== data.total))
          refresh(n => n+1)
        last.current = { id, unread:data.unread, total:data.total }
        setCount(data.unread)
        fail('')
      } catch (e) {
        if (!request.signal.aborted) fail(message(e))
      } finally {
        if (!request.signal.aborted) timer = window.setTimeout(sync,15000)
      }
    }
    void sync()
    changed.addEventListener('refresh',sync)
    document.addEventListener('visibilitychange',sync)
    return () => {
      current?.abort()
      window.clearTimeout(timer)
      changed.removeEventListener('refresh',sync)
      document.removeEventListener('visibilitychange',sync)
    }
  },[plugins])
  useEffect(() => {
    if (!toast) return
    const timer = window.setTimeout(() => announce(undefined),7500)
    return () => window.clearTimeout(timer)
  },[toast])
  function open() {
    announce(undefined)
    show(true)
  }
  async function read(id?: string) {
    lock(true)
    try {
      await api(inboxPath+'/read', id ? {id} : {all:true},'PUT')
      changed.dispatchEvent(new Event('refresh'))
    } catch (e) { fail(message(e)) }
    finally { lock(false) }
  }
  function linkAllowed(href: string) {
    const section = href.slice(1).split(/[/?]/)[0]!
    const rights: Record<string,string> = {clients:'people.read',sales:'sales.read',investors:'sales.investors',employees:'employees.read'}
    if (section === 'module') return plugins.some(p => p.views.page && href.split('?')[0] === '#module/' + p.plugin.id)
    return href.startsWith('#') && (!rights[section] || can(rights[section]))
  }
  function entry(n: Notice) {
    const actions = [...(n.actions ?? [])]
    if (n.href) actions.unshift({label:tr('notice.open'),href:n.href})
    const source = plugins.find(p => p.plugin.id === n.module)
    return <article className="notice-item" key={n.id} data-unread={n.unread}>
      <div className="notice-meta"><span>{source?.plugin.ui.title ?? n.module}</span>
        <time dateTime={n.at}>{new Date(n.at).toLocaleString(locale,{dateStyle:'short',timeStyle:'short'})}</time>
      </div>
      <strong>{n.title}</strong>
      {n.message && <p>{n.message}</p>}
      <div className="notice-actions">
        {actions.map(({label,href,command},i) => {
          const item = command && commands.items.find(c => c.id === n.module + ':' + command)
          if (href ? !linkAllowed(href) : !item) return null
          return <button type="button" key={i} disabled={!!commands.busy} onClick={() => {
            panel.current?.close()
            if (n.unread) void read(n.id)
            if (href) location.hash = href
            else if (item) commands.execute(item)
          }}>{label}</button>
        })}
        {n.unread && <button type="button" aria-label={tr('notice.read')} title={tr('notice.read')}
          disabled={busy} onClick={() => void read(n.id)}><Check /></button>}
      </div>
    </article>
  }
  const title = tr('notice.title')
  return <>
    <Ui id="navigation.notifications">
      <button type="button" className="notice-bell" title={title} aria-haspopup="dialog"
        aria-label={title + ' · ' + tr('notice.unread',{count})} onClick={open}>
        <Bell />{count>0 && <b>{count>99 ? '99+' : count}</b>}
      </button>
    </Ui>
    {(toast || opened) && createPortal(<>
      {toast && !opened && <aside className="card notice-toast" role="status">
        <button type="button" onClick={open}><Bell /><span>{toast.title}</span></button>
        <button type="button" aria-label={tr('dialog.close')} onClick={() => announce(undefined)}><X /></button>
      </aside>}
      {opened && <dialog ref={panel} className="notice-panel" aria-label={title} onClose={() => show(false)}
        onClick={e => { if (e.target === e.currentTarget) panel.current?.close() }}>
        <div>
          <div className="notice-heading">
            <div className="line"><h2>{title}</h2>
              <button type="button" aria-label={tr('dialog.close')} onClick={() => panel.current?.close()}><X /></button>
            </div>
            <div className="line"><span>{tr('notice.unread',{count})}</span>
              <Ui id="notifications.read_all"><button type="button" disabled={!count || busy} onClick={() => void read()}>
                <CheckCheck />{tr('notice.all')}
              </button></Ui>
            </div>
          </div>
          {error && <p role="alert">{error}</p>}
          {history.data?.items.map(entry)}
          {history.data?.total === 0 && <p className="notice-empty"><Bell />{tr('notice.empty')}</p>}
          {history.more}
        </div>
      </dialog>}
    </>,document.body)}
  </>
}
