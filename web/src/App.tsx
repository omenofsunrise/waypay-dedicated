import { dayPeriod, type Period } from './dayPeriod'
import { Landscape } from './Landscape'
import { useTheme } from './theme'
import { coreSections } from './commands'
import { CommandCenter, HomeCommands } from './CommandCenter'
import { tr, locale } from './terms'
import { Dashboard } from './Dashboard'
import { Navigation } from './Navigation'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import {
  ArrowRight,
  LayoutGrid,
  Settings2,
  CalendarDays,
  Blocks,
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
  type User,
  version,
} from './api'
import { useExtensions } from './plugins'
import { useWorkspace, Workspace, type Action } from './model'
import { Ui, Page, Slots, Wait } from './Parts'
import { Employees, Plugins } from './Views'
import { Dialog } from './Dialog'
import { Clients } from './Clients'
function Brand({ name, image }: { name?: string; image?: string }) {
  return (
    <a className="brand" href="#overview">
      <img src={image ?? logo} alt="" />
      <span>{name ?? 'WayPay'}</span>
    </a>
  )
}
function Login({ error }: { error?: string }) {
  return (
    <main className="login">
      <div className="card padded">
        <Brand />
        <h1>{tr('auth.title')}</h1>
        {error && <p role="alert">{error}</p>}
        {instance === 'waypay-demo' ? (
          <button className="primary" onClick={() => location.reload()}>
            {tr('auth.local')}
          </button>
        ) : (
          <>
            <p>{tr('auth.help')}</p>
            {platform && (
              <a href={platform + '/account?instance=' + instance}>
                {tr('auth.cabinet')} <ArrowRight />
              </a>
            )}
            <form
              onSubmit={(e) => {
                e.preventDefault()
                start(String(new FormData(e.currentTarget).get('token')))
              }}
            >
              <label>
                {tr('auth.token')}
                <input
                  required
                  autoComplete="off"
                  type="password"
                  name="token"
                />
              </label>
              <button className="primary">{tr('auth.submit')}</button>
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
  const viewport = useRef<HTMLDivElement>(null)
  type Position = { hash: string; y: number }
  type Route = Position & { saved?: Position; client?: Position }
  const [route, navigate] = useState<Route>(() => ({ hash: location.hash.slice(1), y: 0 }))
  useLayoutEffect(() => {
    const previous = history.scrollRestoration
    history.scrollRestoration = 'manual'
    function change() {
      const hash = location.hash.slice(1)
      const y = viewport.current?.scrollTop ?? 0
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
  useLayoutEffect(() => { viewport.current?.scrollTo(0, route.y) }, [route])
  return { ...route, viewport }
}

function OverviewBanner({ images }: { images?: Partial<Record<Period,string>> }) {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const refresh = () => setNow(new Date())
    const timer = window.setInterval(refresh, 60_000)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [])

  const period = dayPeriod(now.getHours())
  const greeting = tr(`overview.greeting.${period}`)
  const image = images?.[period]
  return <section className="hero" data-period={period}>
    {image ? <img className="landscape" src={image} alt="" /> : <Landscape period={period} />}
    <h1>{tr('overview.title', { greeting })}</h1>
    <p>
      <CalendarDays />
      <time>{now.toLocaleDateString(locale, {
        weekday: 'long', day: 'numeric', month: 'long', year: 'numeric',
      })}</time>
    </p>
    <div className="quick-actions" role="group" aria-label={tr('overview.actions')}>
      <Page route="overview.actions" data={{ instance, version }}>
        <HomeCommands />
      </Page>
    </div>
  </section>
}

function Shell({ user }: { user: User }) {
  const can = (permission: string) =>
    user.owner || !!user.permissions?.includes(permission)
  const [revision, fresh] = useState(0),
    [registry, sync] = useState(0)
  const plugins = useExtensions(registry)
  const [modal, open] = useState<Action>()
  const { hash, saved, client, viewport } = useListNavigation(open)
  const reload = () => fresh((v) => v + 1)
  const refreshPlugins = () => {
    sync((v) => v + 1)
    reload()
  }
  const pages = plugins.list.filter((p) => p.views.page)
  const canNumber = can('sales.read') && can('sales.settings')
  const showPlugins = !canNumber || hash === 'plugins' || hash === 'settings/plugins'
  const sections = [
    ...coreSections(can),
    ...pages.map((p) => ({
      id: 'module/' + p.plugin.id,
      title: p.plugin.ui.title,
      icon: Box,
    })),
  ]
  const nav = [
    { id: 'overview', title: tr('navigation.overview'), icon: LayoutGrid },
    ...sections,
  ]
  const current =
    nav.find(
      (x) =>
        (x.id !== 'sales/new' && x.id === hash) ||
        (x.id.startsWith('module/') && hash.startsWith(x.id + '?')) ||
        (x.id === 'investors' && hash.startsWith('investors?')) ||
        (x.id === 'settings' && ['plugins', 'settings/plugins'].includes(hash)) ||
        (['clients', 'sales'].includes(x.id) && hash.startsWith(x.id + '/')),
    ) || nav[0]!
  const activeItem = sections.some(s => s.id === 'sales/new') && /^sales\/new(?:[/?]|$)/.test(hash) ? 'sales/new' : current.id
  const preferenceKey = JSON.stringify(['waypay.theme',instance,user.user_id])
  const modes = ['default','light','dark','system'] as const
  type Choice = typeof modes[number]
  const [choice, choose] = useState<Choice>(() => {
    try { return modes.find(m => m === localStorage.getItem(preferenceKey)) ?? 'default' }
    catch { return 'default' }
  })
  const theme = useTheme(plugins.list,activeItem,choice === 'default' ? undefined : choice)
  const extension = pages.find((p) => 'module/' + p.plugin.id === current.id)
  const local = instance === 'waypay-demo'
  return (
    <Workspace.Provider
      value={{
        user,
        scrollToTop: () => viewport.current?.scrollTo(0, 0),
        returnList: client?.hash ?? saved?.hash,
        revision,
        can,
        open,
        reload,
        plugins: plugins.list,
        refreshPlugins,
      }}
    >
      <CommandCenter sections={sections}>
      <div className="workspace-shell">
        <Navigation brand={<Brand name={theme.name} image={theme.logo} />} items={nav} current={activeItem} hash={hash} />
        <div className="workspace-content" ref={viewport}>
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
                <Dashboard>
                  <Ui id="overview.banner">
                    <OverviewBanner images={theme.banner} />
                  </Ui>
                </Dashboard>
                <Slots slot="overview" list={plugins.list} />
                <footer>
                  {theme.name ?? 'WayPay Dedicated'} ·{' '}
                  {local
                    ? tr('overview.local')
                    : [instance, version].filter(Boolean).join(' · ')}
                </footer>
              </Page>
            )}
            {current.id === 'settings' && <>
              <label className="theme-picker">{tr('theme.title')}
                <select value={choice} onChange={event => {
                  const value = event.target.value as Choice
                  choose(value)
                  try { localStorage.setItem(preferenceKey,value) } catch { /* session only */ }
                }}>
                  {modes.map(m => <option key={m} value={m}>{tr(`theme.${m}`)}</option>)}
                </select>
              </label>
              {canNumber && (
                <div className="settings-links" role="navigation" aria-label={tr('settings.tabs')}>
                  <Page route="settings.tabs" data={{ hash, showPlugins }}>
                    <Ui id="settings.tab.general"><a href="#settings" aria-current={!showPlugins ? 'page' : undefined}><Settings2 />{tr('settings.general')}</a></Ui>
                    <Ui id="settings.tab.plugins"><a href="#settings/plugins" aria-current={showPlugins ? 'page' : undefined}><Blocks />{tr('settings.plugins')}</a></Ui>
                  </Page>
                </div>
              )}
              {showPlugins
                ? <Page route="plugins" data={{ hash }}><Plugins error={plugins.error} /></Page>
                : <Page route="settings" data={{ hash }}><Settings /></Page>}
            </>}
            {current.id === 'sales' && <Page route="sales" data={{ hash }}><Sales path={hash.slice(6)} /></Page>}
            {current.id === 'employees' && <Employees />}
            {extension && <Slots list={[extension]} slot="page" data={{ hash, recordId: new URLSearchParams(hash.split('?')[1]).get('record') }} />}
          </main>}
        </div>
      </div>
      {modal && <Dialog action={modal} close={() => open(undefined)} />}
      </CommandCenter>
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
  return <p role="alert">{tr('auth.error')}</p>
}
