import { useState, type ReactNode } from 'react'
import { catalog, arrange, type Position, type Widget, type Registration } from './widgets'
import { Customize, ExtensionWidget, WidgetEditor } from './WidgetBoard'
import { RecentClients } from './Clients'
import type { Summary } from './Contracts'
import { tr, locale } from './terms'
import { Ui, Wait, Boundary } from './Parts'
import { GlobalSearch } from './GlobalSearch'
import { ArrowRight, ArrowDownLeft, ArrowUpRight, CalendarDays, ChevronRight, Clock3, FilePenLine, Wallet, type LucideIcon } from 'lucide-react'
import { money, useData } from './api'
import { useWorkspace } from './model'
import { usePagedApi, type ListPage } from './InfiniteList'
import './dashboard.css'
import './widgets.css'

type Sale = { id: string; number: number; customer: string }
type Due = Sale & { amount: number }
type Latest = Sale & { created_at: string; terminated_at: string | null; total: number; goods: string }
const saleLink = (id: string, terminated = false) =>
  '#sales/' + id + '?from=overview&panel=payments' + (terminated ? '&filter=terminated' : '')

function Metric({ icon: Icon, label, amount, hint, tone = '' }: {
  icon: LucideIcon; label: string; amount: number; hint: string; tone?: string
}) {
  return <div className={'home-metric ' + tone} title={hint}>
    <span><Icon />{label}</span><strong>{money(amount)}</strong>
  </div>
}

function OverdueContracts() {
  const { revision } = useWorkspace()
  const { data, error } = useData<{ items: Summary[]; total: number }>(
    '/sales?filter=overdue&limit=3', revision,
  )
  if (!data) return <Wait error={error} />
  if (!data.total) return null
  return (
    <Ui id="overview.overdue_contracts" data={data}>
      <section className="card overdue-summary">

          <div className="line">
            <h2>{tr('overview.overdue_contracts')} {data.total}</h2>
            <Ui id="overview.show_overdue"><a href="#sales/list?filter=overdue">{tr('overview.show_overdue')} <ArrowRight /></a></Ui>
          </div>
          {data.items.map(s => (
            <a className="overdue-item" key={s.id} href={'#sales/' + s.id + '?filter=overdue'}>
              <div>{s.customer}<small>{tr('overview.contract')}{s.number}</small></div>
              <strong>{money(s.overdue)}</strong>
              <ChevronRight />
            </a>
          ))}
      </section>
    </Ui>
  )
}

function DueToday() {
  const { revision } = useWorkspace()
  const due = usePagedApi<ListPage<Due> & { amount: number }>('/sales/due-today', revision)
  return <>{due.data?.total ? <Ui id="overview.due" data={due.data}><section className="card home-block">
      <div className="line"><h2><CalendarDays />{tr('overview.due')} {due.data.total}</h2><strong>{money(due.data.amount)}</strong></div>
      <div className="home-due">{due.data.items.map(d => <a key={d.id} href={saleLink(d.id)}>
        <span>{d.customer}<small>{tr('overview.contract')}{d.number}</small></span><b>{money(d.amount)}</b><ChevronRight />
      </a>)}{due.more}</div>
    </section></Ui> : due.more}</>
}

function LatestSale({ last }: { last?: Latest | null }) {
  return <>{last && <Ui id="overview.latest" data={last}><section className="card home-block">
      <h2><FilePenLine />{tr('overview.latest')}</h2>
      <a href={saleLink(last.id, !!last.terminated_at)}>
        <span>{last.customer}<small>№{last.number} · {new Date(last.created_at).toLocaleString(locale, {
          timeZone: 'Europe/Moscow', dateStyle: 'short', timeStyle: 'short',
        })} {tr('overview.timezone')} {last.goods}{last.terminated_at && (" " + tr('overview.terminated'))}</small></span>
        <b>{money(last.total)}</b><ChevronRight />
      </a>
    </section></Ui>}</>
}

export function Dashboard({ children }: { children: ReactNode }) {
  const { plugins, can, user } = useWorkspace()
  const [editing, edit] = useState(false)
  const [updated, set] = useState<Position[]>()
  const [attempt, retry] = useState(0)
  const { data, error } = useData<Position[]>('/workspace/dashboard', user.user_id + ':' + attempt)
  const saved = updated ?? data
  const { items, sources } = catalog(plugins, can)
  const arranged = arrange(items, saved ?? [])
  return <>
    <div className="home-intro">
      {children}
      {!editing && <Customize disabled={!saved} edit={() => edit(true)} />}
    </div>
    {error && <div role="alert">{error} <button onClick={() => retry(n => n+1)}>{tr('list.retry')}</button></div>}
    {!saved && !error ? <Wait /> : editing ?
      <WidgetEditor key={JSON.stringify(items.map(w => w.id))} items={arranged} reset={items} saved={saved ?? []}
        close={() => edit(false)} commit={layout => { set(layout); edit(false) }} /> :
      <Board items={arranged.filter(w => !w.hidden)} sources={sources} />}
  </>
}

const metrics = new Set(['overview.limit','overview.balance','overview.overdue','overview.income','overview.expense'])

function Board({ items, sources }: { items: Widget[]; sources: Map<string,Registration> }) {
  const { revision } = useWorkspace()
  const has = (...ids: string[]) => items.some(item => ids.includes(item.id))
  // Share each summary request only among visible tiles using its fields.
  const home = useData<{ balance: number; overdue: number; latest: Latest | null }>(
    has('overview.balance','overview.overdue','overview.latest') ? '/sales/overview' : null, revision)
  const cash = useData<{ available: number; income: number; expense: number }>(
    has('overview.limit','overview.income','overview.expense') ? '/sales/overview-cash' : null, revision)

  function content(id: string) {
    switch (id) {
      case 'overview.search': return <Ui id="overview.search"><GlobalSearch /></Ui>
      case 'overview.due': return <DueToday />
      case 'overview.latest': return home.data ? <LatestSale last={home.data.latest} /> : <Wait error={home.error} />
      case 'overview.overdue_contracts': return <OverdueContracts />
      case 'overview.recent_clients': return <RecentClients />
      case 'overview.limit': return cash.data
        ? <Ui id="overview.limit" data={cash.data.available}><Metric icon={Wallet} label={tr(id)} amount={cash.data.available} hint={tr('overview.limit_hint')} /></Ui>
        : <Wait error={cash.error} />
      case 'overview.balance': return home.data
        ? <Ui id="overview.balance" data={home.data.balance}><Metric icon={FilePenLine} label={tr(id)} amount={home.data.balance} hint={tr('overview.balance_hint')} /></Ui>
        : <Wait error={home.error} />
      case 'overview.overdue': return home.data
        ? <Ui id="overview.overdue" data={home.data.overdue}><Metric icon={Clock3} label={tr(id)} amount={home.data.overdue} tone={home.data.overdue ? 'late' : ''} hint={tr('overview.overdue_hint')} /></Ui>
        : <Wait error={home.error} />
      case 'overview.income': return cash.data
        ? <Ui id="overview.income" data={cash.data.income}><Metric icon={ArrowDownLeft} label={tr(id)} amount={cash.data.income} tone="positive" hint={tr('overview.income_hint')} /></Ui>
        : <Wait error={cash.error} />
      case 'overview.expense': return cash.data
        ? <Ui id="overview.expense" data={cash.data.expense}><Metric icon={ArrowUpRight} label={tr(id)} amount={cash.data.expense} hint={tr('overview.expense_hint')} /></Ui>
        : <Wait error={cash.error} />
      default: {
        const source = sources.get(id)
        return source && <ExtensionWidget source={source} />
      }
    }
  }
  function tile(item: Widget, index: number) {
    const metric = metrics.has(item.id)
    return <div key={item.id} style={{order:index}}
      className={'widget-cell size-' + item.size + (metric ? ' card metric-cell' :
        ['overview.search','overview.due','overview.latest'].includes(item.id) ? ' dashboard' : '')}>
      <Boundary>{content(item.id)}</Boundary>
    </div>
  }
  return <div className="widget-board">
    {!items.length && <p>{tr('widget.empty')}</p>}
    <div className="widget-grid">
      {items.some(w => metrics.has(w.id)) && <Ui id="overview.metrics">
        <section className="widget-metrics" aria-label={tr('overview.metrics')}>
          {items.map((w,i) => metrics.has(w.id) && tile(w,i))}
        </section>
      </Ui>}
      {items.map((w,i) => !metrics.has(w.id) && tile(w,i))}
    </div>
  </div>
}
