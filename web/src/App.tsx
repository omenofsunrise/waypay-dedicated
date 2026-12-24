import { useEffect, useState } from 'react'
import {
  ArrowRight,
  LayoutGrid,
  BriefcaseBusiness,
  UsersRound,
  Blocks,
  LogOut,
  ChevronRight,
  Box,
} from 'lucide-react'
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
import { Clients } from './Clients'
function Brand() {
  return (
    <a className="brand" href="#overview">
      <img src={logo} alt="" />
      <span>
        WayPay<small>DEDICATED</small>
      </span>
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
            <p>Откройте сервер в кабинете WayPay Platform.</p>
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
                Токен инстанса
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
    ...(can('people.read')
      ? [
          {
            id: 'clients',
            title: 'Клиенты',
            icon: BriefcaseBusiness,
            detail: 'Клиентская база и статусы',
          },
        ]
      : []),
    {
      id: 'plugins',
      title: 'Расширения',
      icon: Blocks,
      detail: 'Управление модулями и их настройками',
    },
    ...(can('employees.read')
      ? [
          {
            id: 'employees',
            title: 'Сотрудники',
            icon: UsersRound,
            detail: 'Профили, роли и доступ к системе',
          },
        ]
      : []),
    ...pages.map((p) => ({
      id: 'module/' + p.plugin.id,
      title: p.plugin.ui.title,
      icon: Box,
      detail: p.plugin.version,
    })),
  ]
  const nav = [
    { id: 'overview', title: 'Обзор', icon: LayoutGrid },
    ...sections,
  ]
  const current =
    nav.find(
      (x) =>
        x.id === hash || (x.id === 'clients' && hash.startsWith(x.id + '/')),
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
          <nav>
            {nav.map(({ id, title, icon: Icon }) => (
              <a
                key={id}
                href={'#' + id}
                aria-current={current.id === id ? 'page' : undefined}
              >
                <Icon />
                {title}
              </a>
            ))}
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
              <div>
                <div className="eyebrow">
                  <span />
                  {local ? 'Локальный сервер' : instance}
                </div>
                <h1>Рабочее пространство</h1>
                <p>WayPay Dedicated · {local ? 'Локальная сборка' : version}</p>
              </div>
              <svg viewBox="0 0 360 200" aria-hidden="true">
                {Array.from({ length: 15 }, (_, i) => (
                  <rect
                    key={i}
                    x="112"
                    y="24"
                    width="146"
                    height="146"
                    rx="26"
                    transform={
                      'translate(' +
                      (i * 5 - 30) +
                      ' ' +
                      (i * 2 - 14) +
                      ') rotate(' +
                      (i * 3 + 13) +
                      ' 185 97)'
                    }
                  />
                ))}
              </svg>
            </div>
            <h2>Разделы</h2>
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
            <Slots slot="overview" list={plugins.list} />
          </Page>
        )}
        {current.id === 'clients' && (
          <Clients id={hash.split('/')[1] || ''} key={hash} />
        )}
        {current.id === 'employees' && <Employees />}
        {current.id === 'plugins' && <Plugins error={plugins.error} />}
        {extension && <Slots list={[extension]} slot="page" />}
      </main>
      {modal && <Dialog action={modal} close={() => open(undefined)} />}
    </Workspace.Provider>
  )
}
