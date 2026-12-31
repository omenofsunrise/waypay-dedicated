import { useContextMenu } from './useContextMenu'
import { tr } from './terms'
import { useSavedSearch } from './useSavedSearch'
import { usePagedApi, type ListPage } from './InfiniteList'
import { useState } from 'react'
import { ArrowLeft, CalendarDays, ChevronRight, Plus, Search, Star } from 'lucide-react'
import { api, date, terminationDate, message, money, useData } from './api'
import { useWorkspace } from './model'
import { Ui, Title, Page } from './Parts'
import './contracts.css'

export type Summary = {
  stages?: Record<string, { code: string; label: string; revision: number; actor: string; changed_at: string }>
  id: string
  number: number
  investor_id: string
  investor_name: string
  customer: string
  signed: string
  goods: string
  cost: number
  initial_paid: number
  initial: number
  original_total?: number
  total: number
  paid: number
  balance: number
  overdue: number
  favorite: boolean
  terminated_at: string | null
  terminated_by: string | null
  created_at: string
}

const tabs = () => [
  ['all', tr('sales.tab.all')], ['mine', tr('sales.tab.mine')], ['overdue', tr('sales.tab.overdue')],
  ['archive', tr('sales.tab.archive')], ['terminated', tr('sales.tab.terminated')],
] as const

export function Favorite({ sale, updated }: { sale: Summary; updated: () => void }) {
  const [busy, setBusy] = useState(false)
  const label = sale.favorite ? tr('sales.unfavorite') : tr('sales.favorite')
  async function toggle() {
    setBusy(true)
    try {
      await api('/sales/' + sale.id + '/favorite', { favorite: !sale.favorite }, 'PUT')
      updated()
    } catch (e) {
      window.alert(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Ui id="contract.favorite" data={sale}>
      <button className="contract-star" disabled={busy} onClick={toggle}
        aria-label={label} aria-pressed={sale.favorite} title={label + (" " + tr('sales.favorite_hint'))}>
        <Star fill={sale.favorite ? 'currentColor' : 'none'} />
      </button>
    </Ui>
  )
}

function Card({ sale: s, href, updated }: { sale: Summary; href: string; updated: () => void }) {
  const menu = useContextMenu('contract')
  const actions = menu(s, '№' + s.number + ' · ' + s.customer)
  const status = s.terminated_at ? tr('contract.terminated') : !s.balance ? tr('contract.closed') : s.overdue ? tr('contract.overdue') : tr('contract.active')
  const metrics = [
    [tr('sales.cost'), s.cost], [tr('sales.initial'), s.initial_paid], [tr('sales.accrued'), s.total - s.initial],
    [tr('sales.paid'), Math.max(0, s.paid - s.initial_paid)],
  ] as const
  return (
    <article onContextMenu={actions.context} className="card contract-card" data-status={s.terminated_at ? 'terminated' : !s.balance ? 'closed' : s.overdue ? 'overdue' : 'active'}>
      <div className="contract-info">
        <div className="contract-heading">
          <a href={href}>{s.customer}</a>
          {!s.terminated_at && <Favorite sale={s} updated={updated} />}
          <span className="contract-status">{status}</span>
          {Object.entries(s.stages ?? {}).map(([module, stage]) =>
            <span className="contract-stage" key={module} title={module}>{stage.label}</span>)}
          <Page route="contract.card.actions" data={s} />
          {actions.button}
        </div>
        <div className="contract-meta">
          <span>№{s.number}</span>
          <span><CalendarDays />{date(s.signed)}</span>
          <span>{s.goods}</span>
          <span>{tr('sales.investor')} {s.investor_name}</span>
        </div>
        {s.terminated_at ? (
          <small>{tr('contract.terminated')} {terminationDate(s.terminated_at)} {tr('sales.excluded')}</small>
        ) : (
          <dl>
            {metrics.map(([label, amount], index) => (
              <div key={index}>
                <dt>{label}</dt>
                <dd>{money(amount)}</dd>
                {index === 1 && s.initial_paid < s.initial && <small>{tr('sales.unpaid')} {money(s.initial - s.initial_paid)}</small>}
              </div>
            ))}
          </dl>
        )}
      </div>
      {!s.terminated_at && (
        <div className="contract-balance">
          <span>{tr('sales.balance')}</span>
          <strong>{money(s.balance)}</strong>
          <div className="contract-progress" aria-hidden="true">
            <div style={{ width: (s.total ? 100 * s.paid / s.total : 100) + '%' }} />
          </div>
          <span className={s.overdue ? 'arrears' : ''}>{tr('sales.debt')} <b>{money(s.overdue)}</b></span>
        </div>
      )}
      <ChevronRight className="contract-arrow" />
    </article>
  )
}

export function Register({ query, create }: { query: URLSearchParams; create: boolean }) {
  const { revision, reload } = useWorkspace()
  const client = query.get('client') || ''
  const filter = tabs().find(([key]) => key === query.get('filter'))?.[0] ?? 'all'
  const favorite = filter !== 'terminated' && query.get('favorite') === 'true'
  const [search, setSearch] = useSavedSearch('sales:' + client, query.get('search'))
  const stage = query.get('stage') || ''
  const stages = useData<{items: {value: string; label: string}[]}>('/sales/stages', revision)
  const params = new URLSearchParams({ client, filter, search, favorite: String(favorite), stage })
  function link(tab: string, starred: boolean) {
    const next = new URLSearchParams(params)
    next.delete('search')
    next.set('filter', tab)
    next.set('favorite', String(starred && tab !== 'terminated'))
    return '#sales/list?' + next
  }
  const { data, more } = usePagedApi<ListPage<Summary>>('/sales?' + params, revision)
  return (
    <>
      {client && <Ui id="sales.back"><a className="back" href="#sales"><ArrowLeft />{tr('sales.back')}</a></Ui>}
      <Title actions={create && <Ui id="sales.create"><a className="primary" href="#sales/new"><Plus />{tr('sales.create')}</a></Ui>}>
        {client ? tr('sales.by_client') : tr('sales.title')}
      </Title>
      <div className="contract-tools">
        <Ui id="sales.tabs">
          <div className="contract-tabs">
            {tabs().map(([key, title]) => (
              <Ui key={key} id={`sales.tab.${key}`} data={{ filter, href: link(key, favorite) }}>
                <a aria-current={filter === key ? 'page' : undefined}
                  href={link(key, favorite)}>{title}</a>
              </Ui>
            ))}
            {filter !== 'terminated' && (
              <Ui id="sales.tab.favorite">
                <a className="favorite-filter" aria-pressed={favorite} role="button"
                  href={link(filter, !favorite)}>
                  <Star fill={favorite ? 'currentColor' : 'none'} />{tr('sales.tab.favorite')}
                </a>
              </Ui>
            )}
          </div>
        </Ui>
        {(stage || !!stages.data?.items.length) && (
          <Ui id="sales.stage">
            <select className="stage-filter" aria-label={tr('sales.stage')} value={stage} onChange={event => {
              params.set('stage', event.target.value)
              location.hash = link(filter, favorite)
            }}>
              <option value="">{tr('sales.all_stages')}</option>
              {stage && !stages.data?.items.some(item => item.value === stage) && <option value={stage}>{stage}</option>}
              {stages.data?.items.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}
            </select>
          </Ui>
        )}
        <label className="contract-search">
          <Search />
          <Ui id="sales.search">
            <input type="search" aria-label={tr('sales.search')} placeholder={tr('sales.hint')}
              value={search} onChange={e => setSearch(e.target.value)} />
          </Ui>
        </label>
      </div>
      {!data ? more : !data.total ? (
        <div className="empty">{tr('sales.empty')}</div>
      ) : (
        <>
          {data.items.map(s => (
            <Page key={s.id} route="contract.card" data={s}>
              <Card sale={s} href={'#sales/' + s.id + '?' + params} updated={reload} />
            </Page>
          ))}
          {more}
        </>
      )}
    </>
  )
}
