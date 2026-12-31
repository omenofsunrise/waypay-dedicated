import { useTheme } from './theme'
import { CommandButton, CommandCenter } from './CommandCenter'
import { Commands, coreSections, matchCommands } from './commands'
import './dashboard.css'
import './widgets.css'
import { ExtensionWidget } from './WidgetBoard'
import { catalog } from './widgets'
import { useContextMenu } from './useContextMenu'
import type { MenuTarget, MenuTargets } from './contextMenus'
import { ru } from './ru'
import { tr } from './terms'
import { elements } from './elements'
import { createRoot } from 'react-dom/client'
import { useContext, useState } from 'react'
import { Page, Slots } from './Parts'
import { useData } from './api'
import { Workspace } from './model'
import { useExtensions } from './plugins'
import './styles.css'
import './sales.css'
import './deal.css'

const sample = {
  id: 'demo', number: 123, customer: 'Анна Иванова', signed: '2026-01-15',
  total: 7500000, initial: 1500000, balance: 6000000, months: 6,
  extra: { 'wp:reference:code': 'DEMO-10' },
  items: [{ name: 'Телефон', quantity: 1, buy: 6000000, sell: 7500000 }],
  payments: [], lines: [], guarantors: [], related: [],
}
type Manifest = {
  automations?: Record<string, { event?: string; when?: Record<string, string>; steps: { values?: Record<string, string> }[] }>
  id: string
  routes?: { path: string; method: string }[]
  hooks?: { point: string; name: string }[]
  ui?: { rpc?: Record<string, string> }
}
function Console({ manifest, sha }: { manifest: Manifest; sha?: string }) {
  const paths = [
    ...Object.keys(manifest.automations ?? {}).map(name => 'POST /dev/automations/' + name),
    ...(manifest.routes ?? []).map(r => r.method + ' /workspace/http/' + manifest.id + r.path),
    ...(manifest.hooks ?? []).map(h => 'POST /dev/hooks/' + h.point + '/' + h.name),
    ...Object.keys(manifest.ui?.rpc ?? {}).map(method =>
      'POST /workspace/plugins/' + manifest.id + '/' + sha + '/rpc/' + method),
  ]
  const [selected, select] = useState(paths[0] ?? '')
  const [path, changePath] = useState(selected.split(' ')[1] ?? '')
  function example(route: string) {
    const rule = manifest.automations?.[route.replace('POST /dev/automations/', '')]
    if (rule) {
      const fields: Record<string, string> = {}
      for (const step of rule.steps)
        for (const value of Object.values(step.values ?? {}))
          if (value.startsWith('$event.')) fields[value.slice(7)] = 'demo'
      return JSON.stringify({ ...fields, ...rule.when }, null, 2)
    }
    return JSON.stringify({
      signed: sample.signed, first: '2026-02-15', months: 6, initial: sample.initial,
      extra: sample.extra, items: sample.items, client_id: 'demo',
    }, null, 2)
  }
  const [body, setBody] = useState(() => example(selected))
  const [result, setResult] = useState('')
  const [busy, setBusy] = useState(false)
  const method = selected.split(' ')[0]
  if (!paths.length) return null
  async function send() {
    setBusy(true)
    try {
      const url = new URL(path, location.origin)
      if (url.origin !== location.origin) throw Error('Выберите локальный маршрут')
      const response = await fetch(url, {
        method, headers: { 'Content-Type': 'application/json' },
        body: method === 'GET' || !body.trim() ? undefined : JSON.stringify(JSON.parse(body)),
        redirect: 'error',
      })
      const text = await response.text()
      let formatted = text
      try { formatted = JSON.stringify(JSON.parse(text), null, 2) } catch { /* Plain text */ }
      setResult(response.status + ' ' + response.statusText + '\n' + formatted)
    } catch (e) {
      setResult(String(e))
    } finally { setBusy(false) }
  }
  return <section className="card padded" style={{ marginTop: 24 }}>
    <h2>Проверка запросов</h2>
    <label>Метод и маршрут
      <select value={selected} onChange={event => {
        if (selected.startsWith('POST /dev/automations/') || event.target.value.startsWith('POST /dev/automations/'))
          setBody(example(event.target.value))
        select(event.target.value)
        changePath(event.target.value.split(' ')[1] ?? '')
        setResult('')
      }}>
        {paths.map(value => <option key={value}>{value}</option>)}
      </select>
    </label>
    {selected.startsWith('POST /dev/automations/') && <p>Пробный запуск без сохранения. Передайте поля события в теле запроса.</p>}
    <label>Путь с параметрами<input value={path} onChange={event => changePath(event.target.value)} /></label>
    {method !== 'GET' && <label>Тело запроса
      <textarea rows={10} style={{ width: '100%', fontFamily: 'monospace' }}
        value={body} onChange={event => setBody(event.target.value)} />
    </label>}
    <button className="primary" disabled={busy} onClick={send}>Отправить</button>
    {result && <pre role="status" style={{ overflow: 'auto' }}>{result}</pre>}
  </section>
}

function CommandPreview({ ids }: { ids: string[] }) {
  const { items } = useContext(Commands)
  const [query, setQuery] = useState('')
  const available = matchCommands(items.filter(c => ids.includes(c.id)),query)
  return <section className="card padded dashboard">
    <h2>Быстрые команды</h2>
    <input type="search" aria-label="Поиск команды" placeholder="Название или синоним"
      value={query} onChange={event => setQuery(event.target.value)} />
    <div className="home-results">
      {available.map(item => <CommandButton key={item.id} item={item} />)}
      {!available.length && <p>Нет доступных команд по запросу</p>}
    </div>
  </section>
}

function MenuPreview({ target, data }: { target: MenuTarget; data: MenuTargets[MenuTarget] }) {
  const menu = useContextMenu(target, true)
  const actions = menu(data, target)
  return <section className="card padded" onContextMenu={actions.context}>
    {actions.button ? <>Контекстное меню · {target} {actions.button}</> : 'Нет доступных пунктов для этих данных'}
  </section>
}

export function Preview() {
  const [revision, update] = useState(0)
  const reload = () => update(n => n + 1)
  const { list, error } = useExtensions(revision)
  const manifest = useData<Manifest>('/dev/manifest', revision)
  const stages = useData<Record<string, {label: string}>>('/dev/stages', revision)
  const [selected, select] = useState('')
  const [term, filter] = useState('')
  const matches = elements.list().filter(item =>
    [item.id, item.kind, item.label].join(' ').toLowerCase().includes(term.trim().toLowerCase()))
  const [query, search] = useState('')
  const [showTerms, toggleTerms] = useState(false)
  const [raw, edit] = useState(JSON.stringify(sample, null, 2))
  const { items: tiles, sources } = catalog(list, () => true)
  const commandIds = list.flatMap(p => p.commands?.map(c => c.options.id) ?? [])
  const points = [...new Set(list.flatMap(p => [
    ...(p.menus ?? []).map(m => 'menu:' + m.target),
    ...Object.keys(p.views), ...(p.layers ?? []).map(l => l.route),
  ]))]
  const route = selected || points[0] || ''
  useTheme(list,route || 'overview')
  let data, issue
  try {
    data = JSON.parse(raw)
    if (route.startsWith('menu:') && (!data || typeof data !== 'object' || Array.isArray(data))) throw Error()
    if (data?.id === 'demo') data.stages = stages.data ?? {}
    if (route.startsWith('column.schedule.')) data = { sale: data, row: { amount: 1250000, covered: 500000, ...data.row } }
    if (route.startsWith('column.payments.') || route === 'payment.history' || route === 'payment.actions' || route === 'menu:payment')
      data = { sale: data, payment: { id: 'demo-payment', amount: 500000, method: 'till:terminal', extra: { 'wp:till:receipt': '123' }, ...data.payment } }
  } catch { issue = 'Проверьте JSON' }
  return (
    <Workspace.Provider value={{
      user: { user_id: 'dev', owner: true, roles: [], permissions: [] },
      can: () => true, revision, reload, open: () => {}, plugins: list, refreshPlugins: reload,
    }}>
      <main style={{ maxWidth: 1050, margin: '32px auto', padding: 20 }}>
        <h1>Стенд расширений</h1>
        <p>Локальные данные · {manifest.data?.id}</p>
        {sources.size > 0 && <section className="widget-board">
          <h2>Виджеты главной страницы</h2>
          <div className="widget-grid">{tiles.map(tile => {
            const source = sources.get(tile.id)
            return source && <div key={tile.id} className={'widget-cell size-' + tile.size}>
              <ExtensionWidget source={source} />
            </div>
          })}</div>
        </section>}
        {!!commandIds.length && <CommandCenter sections={coreSections(() => true)}>
          <CommandPreview ids={commandIds} />
        </CommandCenter>}
        {Object.values(stages.data ?? {}).map(stage => <p key={stage.label}>{stage.label}</p>)}
        <details style={{ marginBlock: 20 }}>
          <summary>Реестр интерфейса · {elements.list().length}</summary>
          <input type="search" aria-label="Поиск по реестру" placeholder="ID, тип или название"
            value={term} onChange={event => filter(event.target.value)} />
          <div style={{ maxHeight: '40vh', overflow: 'auto' }}>
            {matches.map(item => <p key={item.id}>
              <code>{item.id}</code> · {item.kind} · {item.label}
            </p>)}
            {!matches.length && <p>Совпадений нет</p>}
          </div>
        </details>
        <details style={{ marginBlock: 20 }} onToggle={e => toggleTerms(e.currentTarget.open)}>
          <summary>Словарь ядра · {Object.keys(ru).length}</summary>
          {showTerms && <>
            <input type="search" aria-label="Поиск по словарю" placeholder="Ключ или текст"
              value={query} onChange={event => search(event.target.value)} />
            <div style={{ maxHeight: '40vh', overflow: 'auto', overflowWrap: 'anywhere' }}>
              {Object.entries(ru).map(([key, value]) => {
                const original = typeof value === 'string' ? value : JSON.stringify(value)
                const current = tr(key)
                if (![key, original, current].join(' ').toLowerCase().includes(query.trim().toLowerCase())) return null
                return <p key={key}><code>{key}</code> · {original}
                  {original !== current && <strong> → {current}</strong>}</p>
              })}
            </div>
          </>}
        </details>
        <div className="actions">
          {points.map(point => <button key={point} className={point === route ? 'primary' : ''}
            onClick={() => select(point)}>{point}</button>)}
        </div>
        <details style={{ margin: '20px 0' }}>
          <summary>Тестовые данные</summary>
          <textarea aria-label="JSON" rows={14} style={{ width: '100%', fontFamily: 'monospace' }}
            value={raw} onChange={event => edit(event.target.value)} />
        </details>
        {(error || issue || list[0]?.error) && <p role="alert">{error || issue || list[0]?.error}</p>}
        {!issue && route.startsWith('menu:') && <MenuPreview key={route + revision}
          target={route.slice(5) as MenuTarget} data={data} />}
        {!issue && route && !route.startsWith('menu:') && <Page key={route + revision} route={route} data={data}>
          {(route === 'overview' || route === 'page') && <Slots slot={route} list={list} data={data} />}
        </Page>}
        {manifest.error && <p role="alert">{manifest.error}</p>}
        {manifest.data && (!manifest.data.ui || list[0]) &&
          <Console manifest={manifest.data} sha={list[0]?.plugin.sha256} />}
      </main>
    </Workspace.Provider>
  )
}
createRoot(document.getElementById('root')!).render(<Preview />)
