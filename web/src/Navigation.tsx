import { useEffect, useRef, useSyncExternalStore, type ReactNode } from 'react'
import { LogOut, Menu, X, type LucideIcon } from 'lucide-react'
import { Page } from './Parts'
import { end } from './api'
import { useWorkspace } from './model'
import './navigation.css'

const compact = '(max-width: 1100px)'
function subscribe(update: () => void) {
  const media = window.matchMedia(compact)
  media.addEventListener('change', update)
  return () => media.removeEventListener('change', update)
}

type Item = { id: string; title: string; icon: LucideIcon }
export function Navigation({ items, current, hash, brand }: {
  items: Item[]; current: string; hash: string; brand: ReactNode
}) {
  const { user } = useWorkspace()
  const drawer = useRef<HTMLDialogElement>(null)
  const mobile = useSyncExternalStore(subscribe, () => window.matchMedia(compact).matches, () => false)
  useEffect(() => { drawer.current?.close() }, [hash])
  const context = { hash, current, mobile }
  function link({ id, title, icon: Icon }: Item) {
    const active = current === id
    const href = '#' + id
    return <Page key={id} route={'navigation.item.' + id.replace('/', '.')}
      data={{ ...context, id, title, href, active, Icon }}>
      <a href={href} aria-current={active ? 'page' : undefined} title={title} aria-label={title}>
        <Icon aria-hidden="true" /><span>{title}</span>
      </a>
    </Page>
  }
  const sidebar = (
    <nav className="workspace-menu" aria-label="Основные разделы" onClick={event => {
      if (event.target instanceof Element && event.target.closest('a[href]')) drawer.current?.close()
    }}>
      <Page route="navigation.sidebar" data={context}>
        {items.filter(item => item.id !== 'settings' && !item.id.startsWith('module/')).map(link)}
        <Page route="sidebar.items" data={context} />
        {items.filter(item => item.id.startsWith('module/')).map(link)}
      </Page>
    </nav>
  )
  return <>
    <header className="workspace-header">
      {mobile && <button aria-label="Открыть меню" aria-haspopup="dialog" onClick={() => drawer.current?.showModal()}><Menu /></button>}
      {brand}
      <div className="workspace-tools">
        <Page route="navigation.toolbar" data={context}>
          {items.filter(item => item.id === 'settings').map(link)}
          <span className="workspace-role">{user.owner ? 'Владелец' : 'Сотрудник'}</span>
          <Page route="navigation.logout" data={context}>
            <button aria-label="Выйти" title="Выйти" onClick={end}><LogOut /></button>
          </Page>
        </Page>
      </div>
    </header>
    {mobile ? <dialog className="workspace-drawer" ref={drawer} aria-label="Меню"
      onClick={event => { if (event.target === event.currentTarget) drawer.current?.close() }}>
      <div className="drawer-body">
        <div className="line"><h2>Меню</h2>
          <button aria-label="Закрыть меню" onClick={() => drawer.current?.close()}><X /></button>
        </div>
        {sidebar}
      </div>
    </dialog> : <aside className="workspace-rail">{sidebar}</aside>}
  </>
}
