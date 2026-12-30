import { Dashboard } from './Dashboard'
import type { Summary } from './Contracts'
import { Navigation } from './Navigation'
import { useEffect, useLayoutEffect, useState } from 'react'
import {
  ArrowRight,
  Wallet,
  LayoutGrid,
  ContactRound,
  FilePenLine,
  FilePlus2,
  Settings2,
  CalendarDays,
  UserRoundPlus,
  UsersRound,
  Blocks,
  ChevronRight,
  Box,
} from 'lucide-react'
import { Settings } from './Settings'
import { Investors } from './Investors'
import { Sales } from './Sales'
import logo from './waypay.svg'
import {
  connected,
  instance,
  platform,
  start,
  useData,
  money,
  type User,
  version,
} from './api'
import { useExtensions } from './plugins'
import { useWorkspace, Workspace, type Action } from './model'
import { Page, Slots, Wait } from './Parts'
import { Employees, Plugins } from './Views'
import { Dialog } from './Dialog'
import { Clients, RecentClients } from './Clients'
function Brand() {
  return (
    <a className="brand" href="#overview">
      <img src={logo} alt="" />
      <span>WayPay</span>
    </a>
  )
}
function Login({ error }: { error?: string }) {
  return (
    <main className="login">
      <div className="card padded">
        <Brand />
        <h1>Вход в систему</h1>
        {error && <p role="alert">{error}</p>}
        {instance === 'waypay-demo' ? (
          <button className="primary" onClick={() => location.reload()}>
            Войти локально
          </button>
        ) : (
          <>
            <p>Для входа откройте сервер в кабинете WayPay Platform.</p>
            {platform && (
              <a href={platform + '/account?instance=' + instance}>
                Перейти в кабинет <ArrowRight />
              </a>
            )}
            <form
              onSubmit={(e) => {
                e.preventDefault()
                start(String(new FormData(e.currentTarget).get('token')))
              }}
            >
              <label>
                Токен доступа
                <input
                  required
                  autoComplete="off"
                  type="password"
                  name="token"
                />
              </label>
              <button className="primary">Войти</button>
            </form>
          </>
        )}
      </div>
    </main>
  )
}
export function App() {
  const [session, set] = useState(0)
  useEffect(() => {
    const update = () => set((i) => i + 1)
    window.addEventListener('session', update)
    return () => window.removeEventListener('session', update)
  }, [])
  return connected() ? <Session key={session} /> : <Login />
}
function Session() {
  const me = useData<User>('/employees/me')
  return me.data ? (
    <Shell user={me.data} />
  ) : me.error ? (
    <Login error={me.error} />
  ) : (
    <Wait />
  )
}
function listRoute(hash: string) {
  return ['clients', 'investors', 'sales', 'sales/list'].includes(hash.split('?')[0]!)
}

// Keep only the originating list mounted while a card is open. Its filters,
// expanded journals and loaded rows are ready before the browser paints Back.
function useListNavigation(close: (action?: Action) => void) {
  type Position = { hash: string; y: number }
  type Route = Position & { saved?: Position; client?: Position }
  const [route, navigate] = useState<Route>(() => ({ hash: location.hash.slice(1), y: 0 }))
  useLayoutEffect(() => {
    const previous = history.scrollRestoration
    history.scrollRestoration = 'manual'
    function change() {
      const hash = location.hash.slice(1)
      const y = window.scrollY
      const card = /^(clients|sales)\/(?!new(?:[/?]|$)|list(?:[?]|$))[^/?]+/.test(hash)
      navigate(old => ({
        hash, y: old.saved?.hash === hash ? old.saved.y : old.client?.hash === hash ? old.client.y : 0,
        client: card && hash.startsWith('sales/')
          ? (old.hash.startsWith('clients/') && old.hash !== 'clients/new' ? { hash: old.hash, y } : old.client)
          : undefined,
        saved: card ? (listRoute(old.hash) ? { hash: old.hash, y } : old.saved) : undefined,
      }))
      close()
    }
    window.addEventListener('hashchange', change)
    return () => {
      history.scrollRestoration = previous
      window.removeEventListener('hashchange', change)
    }
  }, [close])
  useLayoutEffect(() => { window.scrollTo(0, route.y) }, [route])
  return route
}

function Shell({ user }: { user: User }) {
  const can = (permission: string) =>
    user.owner || !!user.permissions?.includes(permission)
  const [revision, fresh] = useState(0),
    [registry, sync] = useState(0)
  const plugins = useExtensions(registry)
  const [modal, open] = useState<Action>()
  const { hash, saved, client } = useListNavigation(open)
  const reload = () => fresh((v) => v + 1)
  const refreshPlugins = () => {
    sync((v) => v + 1)
    reload()
  }
  const pages = plugins.list.filter((p) => p.views.page)
  const canCreateSale = can('sales.read') && can('sales.create') && can('people.read')
  const canNumber = can('sales.read') && can('sales.settings')
  const showPlugins = !canNumber || hash === 'plugins' || hash === 'settings/plugins'
  const sections = [
    ...(canCreateSale ? [{ id: 'sales/new', title: 'Новая рассрочка', icon: FilePlus2 }] : []),
    ...(can('sales.read')
      ? [
          {
            id: 'sales',
            title: 'Рассрочки',
            icon: FilePenLine,
          },
        ]
      : []),
    ...(can('people.read')
      ? [
          {
            id: 'clients',
            title: 'Клиенты',
            icon: ContactRound,
          },
        ]
      : []),
    ...(can('sales.investors') ? [{ id: 'investors', title: 'Финансы', icon: Wallet }] : []),
    ...(can('employees.read')
      ? [
          {
            id: 'employees',
            title: 'Сотрудники',
            icon: UsersRound,
          },
        ]
      : []),
    {
      id: 'settings',
      title: 'Настройки',
      icon: Settings2,
    },
    ...pages.map((p) => ({
      id: 'module/' + p.plugin.id,
      title: p.plugin.ui.title,
      icon: Box,
    })),
  ]
  const nav = [
    { id: 'overview', title: 'Главная', icon: LayoutGrid },
    ...sections,
  ]
  const current =
    nav.find(
      (x) =>
        (x.id !== 'sales/new' && x.id === hash) ||
        (x.id === 'investors' && hash.startsWith('investors?')) ||
        (x.id === 'settings' && ['plugins', 'settings/plugins'].includes(hash)) ||
        (['clients', 'sales'].includes(x.id) && hash.startsWith(x.id + '/')),
    ) || nav[0]!
  const activeItem = canCreateSale && /^sales\/new(?:[/?]|$)/.test(hash) ? 'sales/new' : current.id
  const extension = pages.find((p) => 'module/' + p.plugin.id === current.id)
  const local = instance === 'waypay-demo'
  return (
    <Workspace.Provider
      value={{
        user,
        returnList: client?.hash ?? saved?.hash,
        revision,
        can,
        open,
        reload,
        plugins: plugins.list,
        refreshPlugins,
      }}
    >
      <div className="workspace-shell">
        <Navigation brand={<Brand />} items={nav} current={activeItem} hash={hash} />
        {(saved || listRoute(hash)) && (
          <main key={saved?.hash ?? hash} hidden={!!saved}>
            <Directory hash={saved?.hash ?? hash} />
          </main>
        )}
        {can('people.read') && (client || hash.startsWith('clients/')) && (
          <main key="client-card" hidden={!!client}>
            <Page route="clients" data={{ hash: client?.hash ?? hash }}>
              <Clients id={(client?.hash ?? hash).split('/')[1] || ''} />
            </Page>
          </main>
        )}
        {!listRoute(hash) && current.id !== 'clients' && <main key={current.id + '-page'}>
          {current.id === 'overview' && (
            <Page route="overview" data={{ instance, version }}>
              <section className="hero">
                <h1>Главная</h1>
                <p>
                  <CalendarDays />
                  <time>{new Date().toLocaleDateString('ru-RU', {
                    weekday: 'long', day: 'numeric', month: 'long', year: 'numeric',
                  })}</time>
                </p>
                <div className="quick-actions" role="group" aria-label="Быстрые действия">
                  <Page route="overview.actions" data={{ instance, version }}>
                    {canCreateSale && (
                      <a href="#sales/new"><FilePenLine />Новая рассрочка</a>
                    )}
                    {can('people.read') && can('people.manage') && (
                      <a href="#clients/new"><UserRoundPlus />Новый клиент</a>
                    )}
                  </Page>
                </div>
              </section>
              <Dashboard sections={sections} />
              {can('sales.read') && <OverdueContracts />}
              {can('people.read') && <RecentClients />}
              <Slots slot="overview" list={plugins.list} />
              <footer>
                WayPay Dedicated ·{' '}
                {local
                  ? 'Локальный сервер'
                  : [instance, version].filter(Boolean).join(' · ')}
              </footer>
            </Page>
          )}
          {current.id === 'settings' && <>
            {canNumber && (
              <div className="settings-links" role="navigation" aria-label="Разделы настроек">
                <Page route="settings.tabs" data={{ hash, showPlugins }}>
                  <a href="#settings" aria-current={!showPlugins ? 'page' : undefined}><Settings2 />Общие</a>
                  <a href="#settings/plugins" aria-current={showPlugins ? 'page' : undefined}><Blocks />Расширения</a>
                </Page>
              </div>
            )}
            {showPlugins
              ? <Page route="plugins" data={{ hash }}><Plugins error={plugins.error} /></Page>
              : <Page route="settings" data={{ hash }}><Settings /></Page>}
          </>}
          {current.id === 'sales' && <Page route="sales" data={{ hash }}><Sales path={hash.slice(6)} /></Page>}
          {current.id === 'employees' && <Employees />}
          {extension && <Slots list={[extension]} slot="page" />}
        </main>}
      </div>
      {modal && <Dialog action={modal} close={() => open(undefined)} />}
    </Workspace.Provider>
  )
}

function Directory({ hash }: { hash: string }) {
  const { can } = useWorkspace()
  if (hash === 'clients' && can('people.read'))
    return <Page route="clients" data={{ hash }}><Clients id="" /></Page>
  if (hash.split('?')[0] === 'investors' && can('sales.investors'))
    return <Page route="investors" data={{ hash }}><Investors query={new URLSearchParams(hash.split('?')[1])} /></Page>
  if (hash.startsWith('sales') && can('sales.read'))
    return <Page route="sales" data={{ hash }}><Sales path={hash.slice(6)} /></Page>
  return <p role="alert">Нет доступа к разделу</p>
}

function OverdueContracts() {
  const { revision } = useWorkspace()
  const { data, error } = useData<{ items: Summary[]; total: number }>(
    '/sales?filter=overdue&limit=3', revision,
  )
  if (!data) return <Wait error={error} />
  if (!data.total) return null
  return (
    <section className="card overdue-summary">

        <div className="line">
          <h2>Договоры с просрочкой · {data.total}</h2>
          <a href="#sales/list?filter=overdue">Показать все <ArrowRight /></a>
        </div>
        {data.items.map(s => (
          <a className="overdue-item" key={s.id} href={'#sales/' + s.id + '?filter=overdue'}>
            <div>{s.customer}<small>Договор №{s.number}</small></div>
            <strong>{money(s.overdue)}</strong>
            <ChevronRight />
          </a>
        ))}
    </section>
  )
}
