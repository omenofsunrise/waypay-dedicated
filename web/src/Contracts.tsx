import { useState } from 'react'
import { ArrowLeft, CalendarDays, ChevronRight, Plus, Search, Star } from 'lucide-react'
import { api, date, terminationDate, message, money, useData } from './api'
import { useWorkspace } from './model'
import { Title, Wait, Page } from './Parts'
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

const tabs = [
  ['all', 'Все'], ['mine', 'Свои'], ['overdue', 'Просрочка'],
  ['archive', 'В архиве'], ['terminated', 'Расторгнутые'],
] as const

export function Favorite({ sale, updated }: { sale: Summary; updated: () => void }) {
  const [busy, setBusy] = useState(false)
  const label = sale.favorite ? 'Убрать из избранного' : 'Добавить в избранное'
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
    <button className="contract-star" disabled={busy} onClick={toggle}
      aria-label={label} aria-pressed={sale.favorite} title={label + ' для всех сотрудников'}>
      <Star fill={sale.favorite ? 'currentColor' : 'none'} />
    </button>
  )
}

function Card({ sale: s, href, updated }: { sale: Summary; href: string; updated: () => void }) {
  const status = s.terminated_at ? 'Расторгнут' : !s.balance ? 'Закрыт' : s.overdue ? 'Просрочка' : 'Активный'
  const metrics = [
    ['Стоимость', s.cost], ['Аванс', s.initial_paid], ['Начислено', s.total - s.initial],
    ['Уплачено', Math.max(0, s.paid - s.initial_paid)],
  ] as const
  return (
    <article className="card contract-card" data-status={status}>
      <div className="contract-info">
        <div className="contract-heading">
          <a href={href}>{s.customer}</a>
          {!s.terminated_at && <Favorite sale={s} updated={updated} />}
          <span className="contract-status">{status}</span>
          {Object.entries(s.stages ?? {}).map(([module, stage]) =>
            <span className="contract-stage" key={module} title={module}>{stage.label}</span>)}
          <Page route="contract.card.actions" data={s} />
        </div>
        <div className="contract-meta">
          <span>№{s.number}</span>
          <span><CalendarDays />{date(s.signed)}</span>
          <span>{s.goods}</span>
          <span>Инвестор · {s.investor_name}</span>
        </div>
        {s.terminated_at ? (
          <small>Расторгнут {terminationDate(s.terminated_at)} · Исключён из расчётов</small>
        ) : (
          <dl>
            {metrics.map(([label, amount]) => (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{money(amount)}</dd>
                {label === 'Аванс' && s.initial_paid < s.initial && <small>Не внесено {money(s.initial - s.initial_paid)}</small>}
              </div>
            ))}
          </dl>
        )}
      </div>
      {!s.terminated_at && (
        <div className="contract-balance">
          <span>Остаток</span>
          <strong>{money(s.balance)}</strong>
          <div className="contract-progress" aria-hidden="true">
            <div style={{ width: (s.total ? 100 * s.paid / s.total : 100) + '%' }} />
          </div>
          <span className={s.overdue ? 'arrears' : ''}>Долг <b>{money(s.overdue)}</b></span>
        </div>
      )}
      <ChevronRight className="contract-arrow" />
    </article>
  )
}

export function Register({ query, create }: { query: URLSearchParams; create: boolean }) {
  const { revision, reload } = useWorkspace()
  const client = query.get('client') || ''
  const filter = tabs.find(([key]) => key === query.get('filter'))?.[0] ?? 'all'
  const favorite = filter !== 'terminated' && query.get('favorite') === 'true'
  const [search, setSearch] = useState(query.get('search') || '')
  const offset = Math.max(0, Number(query.get('offset')) || 0)
  const stage = query.get('stage') || ''
  const stages = useData<{items: {value: string; label: string}[]}>('/sales/stages', revision)
  const params = new URLSearchParams({ client, filter, search, favorite: String(favorite), stage })
  function link(tab: string, starred: boolean, start = 0) {
    const next = new URLSearchParams(params)
    next.set('filter', tab)
    next.set('favorite', String(starred && tab !== 'terminated'))
    next.set('offset', String(start))
    return '#sales/list?' + next
  }
  const { data, error } = useData<{ items: Summary[]; total: number }>(
    '/sales?' + params + '&offset=' + offset, revision,
  )
  return (
    <>
      {client && <a className="back" href="#sales"><ArrowLeft />Все рассрочки</a>}
      <Title actions={create && <a className="primary" href="#sales/new"><Plus />Новая рассрочка</a>}>
        {client ? 'Рассрочки клиента' : 'Рассрочки'}
      </Title>
      <div className="contract-tools">
        <div className="contract-tabs">
          {tabs.map(([key, title]) => (
            <a key={key} aria-current={filter === key ? 'page' : undefined}
              href={link(key, favorite)}>{title}</a>
          ))}
          {filter !== 'terminated' && (
            <a className="favorite-filter" aria-pressed={favorite} role="button"
              href={link(filter, !favorite)}>
              <Star fill={favorite ? 'currentColor' : 'none'} />Избранные
            </a>
          )}
        </div>
        {(stage || !!stages.data?.items.length) && (
          <select className="stage-filter" aria-label="Статус расширения" value={stage} onChange={event => {
            params.set('stage', event.target.value)
            location.hash = link(filter, favorite)
          }}>
            <option value="">Все статусы расширений</option>
            {stage && !stages.data?.items.some(item => item.value === stage) && <option value={stage}>{stage}</option>}
            {stages.data?.items.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}
          </select>
        )}
        <label className="contract-search">
          <Search />
          <input type="search" aria-label="Поиск рассрочек" placeholder="Клиент, товар или номер"
            value={search} onChange={e => {
              const value = e.target.value
              setSearch(value)
              if (offset) {
                params.set('search', value)
                location.replace(link(filter, favorite))
              }
            }} />
        </label>
      </div>
      {!data ? <Wait error={error} /> : !data.total ? (
        <div className="empty">Нет договоров по выбранным условиям</div>
      ) : (
        <>
          {data.items.map(s => (
            <Page key={s.id} route="contract.card" data={s}>
            <Card sale={s} href={'#sales/' + s.id + '?' + params + '&offset=' + offset}
              updated={() => {
                if (favorite && offset && data.items.length === 1) location.replace(link(filter, favorite, offset - 30))
                else reload()
              }} />
            </Page>
          ))}
          {(offset > 0 || data.total > 30) && (
            <div className="line padded">
              <button disabled={!offset} onClick={() => location.hash = link(filter, favorite, offset - 30)}>Назад</button>
              {offset + 1}–{offset + data.items.length} из {data.total}
              <button disabled={offset + 30 >= data.total} onClick={() => location.hash = link(filter, favorite, offset + 30)}>Далее</button>
            </div>
          )}
        </>
      )}
    </>
  )
}
