import { useEffect, useState } from 'react'
import {
  ArrowRight,
  LayoutGrid,
  ContactRound,
  ShoppingBag,
  Settings2,
  CalendarDays,
  UsersRound,
  Blocks,
  LogOut,
  ChevronRight,
  Box,
} from 'lucide-react'
import { Settings } from './Settings'
import { Sales } from './Sales'
import logo from './waypay.svg'
import {
  connected,
  instance,
  platform,
  end,
  start,
  useData,
  type User,
  version,
} from './api'
import { useExtensions } from './plugins'
import { Workspace, type Action } from './model'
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
function Shell({ user }: { user: User }) {
  const can = (permission: string) =>
    user.owner || !!user.permissions?.includes(permission)
  const [revision, fresh] = useState(0),
    [registry, sync] = useState(0)
  const plugins = useExtensions(registry)
  const [modal, open] = useState<Action>()
  const [hash, setHash] = useState(location.hash.slice(1))
  useEffect(() => {
    const change = () => {
      setHash(location.hash.slice(1))
      open(undefined)
      window.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  const reload = () => fresh((v) => v + 1)
  const refreshPlugins = () => {
    sync((v) => v + 1)
    reload()
  }
  const pages = plugins.list.filter((p) => p.views.page)
  const sections = [
    ...(can('sales.read')
      ? [
          {
            id: 'sales',
            title: 'Рассрочки',
            icon: ShoppingBag,
            detail: 'Товары и графики платежей',
          },
        ]
      : []),
    ...(can('people.read')
      ? [
          {
            id: 'clients',
            title: 'Клиенты',
            icon: ContactRound,
            detail: 'Контакты и документы',
          },
        ]
      : []),
    ...(can('employees.read')
      ? [
          {
            id: 'employees',
            title: 'Сотрудники',
            icon: UsersRound,
            detail: 'Роли и доступ',
          },
        ]
      : []),
    {
      id: 'plugins',
      title: 'Расширения',
      icon: Blocks,
      detail: 'Настройка модулей',
    },
    ...(can('sales.read') && can('sales.settings') ? [{
      id: 'settings',
      title: 'Настройки',
      icon: Settings2,
      detail: 'Общие настройки и нумерация договоров',
    }] : []),
    ...pages.map((p) => ({
      id: 'module/' + p.plugin.id,
      title: p.plugin.ui.title,
      icon: Box,
      detail: p.plugin.version,
    })),
  ]
  const nav = [
    { id: 'overview', title: 'Главная', icon: LayoutGrid },
    ...sections,
  ]
  const current =
    nav.find(
      (x) =>
        x.id === hash ||
        (['clients', 'sales'].includes(x.id) && hash.startsWith(x.id + '/')),
    ) || nav[0]!
  const extension = pages.find((p) => 'module/' + p.plugin.id === current.id)
  const local = instance === 'waypay-demo'
  return (
    <Workspace.Provider
      value={{
        user,
        revision,
        can,
        open,
        reload,
        plugins: plugins.list,
        refreshPlugins,
      }}
    >
      <header>
        <div className="bar">
          <Brand />
          <nav aria-label="Основные разделы">
            {nav.map(({ id, title, icon: Icon }) => (
              <a
                key={id}
                href={'#' + id}
                aria-current={current.id === id ? 'page' : undefined}
              >
                <Icon />
                <span>{title}</span>
              </a>
            ))}
            <Page route="sidebar.items" data={{ hash }} />
          </nav>
          <div className="profile">
            {user.owner ? 'Владелец' : 'Сотрудник'}
            <button aria-label="Выйти" title="Выйти" onClick={end}>
              <LogOut />
            </button>
          </div>
        </div>
      </header>
      <main key={current.id}>
        {current.id === 'overview' && (
          <Page route="overview" data={{ instance, version }}>
            <div className="hero">
              <h1>Рабочее пространство</h1>
              <p>
                <CalendarDays />
                <time>
                  {new Date().toLocaleDateString('ru-RU', {
                    weekday: 'long',
                    day: 'numeric',
                    month: 'long',
                  })}
                </time>
              </p>
            </div>
            <div className="grid">
              {sections.map(({ id, title, icon: Icon, detail }) => (
                <a className="card section" href={'#' + id} key={id}>
                  <i>
                    <Icon />
                  </i>
                  <div>
                    <b>{title}</b>
                    <small>{detail}</small>
                  </div>
                  <ChevronRight />
                </a>
              ))}
            </div>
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
        {current.id === 'settings' && <Page route="settings" data={{ hash }}><Settings /></Page>}
        {current.id === 'sales' && <Page route="sales" data={{ hash }}><Sales path={hash.slice(6)} /></Page>}
        {current.id === 'clients' && <Page route="clients" data={{ hash }}><Clients id={hash.split('/')[1] || ''} /></Page>}
        {current.id === 'employees' && <Employees />}
        {current.id === 'plugins' && <Page route="plugins" data={{ hash }}><Plugins error={plugins.error} /></Page>}
        {extension && <Slots list={[extension]} slot="page" />}
      </main>
      {modal && <Dialog action={modal} close={() => open(undefined)} />}
    </Workspace.Provider>
  )
}
