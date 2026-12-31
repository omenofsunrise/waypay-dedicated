import { NotificationCenter } from './NotificationCenter'
import { tr } from './terms'
import { useEffect, useRef, useSyncExternalStore, type ReactNode } from 'react'
import { LogOut, Menu, X, type LucideIcon } from 'lucide-react'
import { Ui, Page } from './Parts'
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
  const { user, plugins } = useWorkspace()
  const drawer = useRef<HTMLDialogElement>(null)
  const mobile = useSyncExternalStore(subscribe, () => window.matchMedia(compact).matches, () => false)
  useEffect(() => { drawer.current?.close() }, [hash])
  const context = { hash, current, mobile }
  // Relocate only entries already granted by the core.
  const sorted = items.map(item => {
    const route = 'navigation.item.' + item.id.replace('/', '.')
    const patches = plugins.flatMap(p => (p.layers ?? [])
      .filter(l => l.route === route && l.patch)
      .map(l => ({ ...l, id: p.plugin.id })))
      .sort((a,b) => a.order - b.order || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
    let toolbar = item.id === 'settings'
    let order = 0
    for (const { patch } of patches) {
      if (patch?.placement) toolbar = patch.placement === 'toolbar'
      order = patch?.position === 'start' ? -2147483648 : patch?.position === 'end' ? 2147483647 : patch?.order ?? order
    }
    return { item, toolbar, order }
  }).sort((a,b) => a.order - b.order)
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
    <nav className="workspace-menu" aria-label={tr('navigation.menu')} onClick={event => {
      if (event.target instanceof Element && event.target.closest('a[href]')) drawer.current?.close()
    }}>
      <Page route="navigation.sidebar" data={context}>
        {sorted.filter(x => !x.toolbar && !x.item.id.startsWith('module/')).map(x => link(x.item))}
        <Page route="sidebar.items" data={context} />
        {items.filter(item => item.id.startsWith('module/')).map(link)}
      </Page>
    </nav>
  )
  return <>
    <header className="workspace-header">
      {mobile && <Ui id="navigation.open"><button aria-label={tr('navigation.open')} aria-haspopup="dialog" onClick={() => drawer.current?.showModal()}><Menu /></button></Ui>}
      {brand}
      <div className="workspace-tools">
        <Page route="navigation.toolbar" data={context}>
          <NotificationCenter key={user.user_id} />
          {sorted.filter(x => x.toolbar).map(x => link(x.item))}
          <span className="workspace-role">{user.owner ? tr('navigation.owner') : tr('navigation.employee')}</span>
          <Page route="navigation.logout" data={context}>
            <button aria-label={tr('navigation.logout')} title={tr('navigation.logout')} onClick={end}><LogOut /></button>
          </Page>
        </Page>
      </div>
    </header>
    {mobile ? <dialog className="workspace-drawer" ref={drawer} aria-label={tr('navigation.mobile')}
      onClick={event => { if (event.target === event.currentTarget) drawer.current?.close() }}>
      <div className="drawer-body">
        <div className="line"><h2>{tr('navigation.mobile')}</h2>
          <Ui id="navigation.close"><button aria-label={tr('navigation.close')} onClick={() => drawer.current?.close()}><X /></button></Ui>
        </div>
        {sidebar}
      </div>
    </dialog> : <aside className="workspace-rail">{sidebar}</aside>}
  </>
}
