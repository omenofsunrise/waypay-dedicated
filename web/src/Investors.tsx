import { useSavedSearch } from './useSavedSearch'
import { usePagedApi, type ListPage } from './InfiniteList'
import { NameInput } from './NameInput'
import { Cash, CashForm } from './Cash'
import { cashActions } from './financeActions'
import { editPhone, phonePattern } from './client-input'
import { RublesInput } from './RublesInput'
import { rubles } from './rubles'
import { useState, type FormEvent } from 'react'
import { Building2, Plus, UserRound, UsersRound, Wallet, Search, ArrowDownLeft, ArrowUpRight } from 'lucide-react'
import { api, date, field, message, money } from './api'
import { useWorkspace } from './model'
import { Title, Page } from './Parts'
import { DateInput } from './DateInput'

type Investor = {
  id: string; account_id: string; balance: number; phone?: string; nickname: string; name: string; full_name?: string; investor_kind: string
  archived_at?: string; capital: number; profit: number; percent: number | null
  budget: { id: string; balance: number; income: number; expenses: number } | null
  history_total: number
}
const path = '/sales/investors'
const today = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })
const percent = (n: number) => n.toLocaleString('ru-RU', { maximumFractionDigits: 8 }) + ' %'

function InvestorForm({ investor, cancel }: { investor?: Investor; cancel: () => void }) {
  const { reload } = useWorkspace()
  const [sharePercent, setSharePercent] = useState('')
  const [phone, setPhone] = useState('')
  const [error, fail] = useState('')
  const [busy, lock] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const d = new FormData(e.currentTarget)
    lock(true)
    fail('')
    try {
      const share = { percent: field(d, 'percent').replace(',', '.'), date: field(d, 'date') }
      if (investor) await api(path + '/' + investor.id + '/shares', share)
      else {
        const investment = rubles(field(d, 'investment'))
        if (!investment) throw Error('Введите сумму инвестиции больше нуля')
        await api(path, {
          ...share, nickname: field(d, 'nickname'), investment,
          person: {
            last_name: field(d, 'last_name'), first_name: field(d, 'first_name'),
            middle_name: field(d, 'middle_name'), phone: field(d, 'phone'),
          },
        })
      }
      reload()
      cancel()
    } catch (e) { fail(message(e)) }
    finally { lock(false) }
  }
  return <form onSubmit={submit} className="finance-form">
    <fieldset disabled={busy}>
      {!investor && <>
        <label>Никнейм<input name="nickname" required maxLength={120} /></label>
        <label>Фамилия<NameInput name="last_name" /></label>
        <label>Имя<NameInput name="first_name" /></label>
        <label>Отчество<NameInput name="middle_name" /></label>
        <label>Телефон<input name="phone" type="tel" required pattern={phonePattern} placeholder="+7 (___) ___-__-__"
          value={phone} onChange={e => { editPhone(e.currentTarget, phone); setPhone(e.currentTarget.value) }} /></label>
      </>}
      <label>Доля инвестора в прибыли, %
        <input name="percent" inputMode="decimal" placeholder="0–100" required
          value={sharePercent} pattern="([0-9]{1,2}([.,][0-9]{1,8})?|100([.,]0{1,8})?)"
          onChange={e => {
            const value = e.currentTarget.value
            if (/^(?:[0-9]{1,2}(?:[.,][0-9]{0,8})?|100(?:[.,]0{0,8})?)?$/.test(value)) {
              setSharePercent(value)
            }
          }} />
      </label>
      {!investor && <label>Инвестиция, ₽<RublesInput name="investment" /></label>}
      <label>{investor ? 'Дата изменения' : 'Дата инвестиции'}<DateInput name="date" defaultValue={today()} required /></label>
      <div className="actions">
        <button type="button" onClick={cancel}>Отмена</button>
        <button className="primary">Сохранить</button>
      </div>
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>
}

function ShareHistory({ item }: { item: Investor }) {
  const { revision, user } = useWorkspace()
  const [expanded, setExpanded] = useState(false)
  const { data, more } = usePagedApi<ListPage<{ date: string; percent: number; actor: string }>>(
    expanded ? path + '/' + item.id + '/shares' : null, revision,
  )
  return <details onToggle={event => setExpanded(event.currentTarget.open)}>
    <summary>История долей · {item.history_total}</summary>
    {data?.items.map(row => <div className="finance-row" key={row.date}>
      <span>С {date(row.date)}</span><span>{row.actor === user.user_id ? 'Вы' : row.actor}</span><b>{percent(row.percent)}</b>
    </div>)}
    {more}
  </details>
}

function InvestorCard({ item, budget }: { item: Investor; budget: string }) {
  const { reload, can } = useWorkspace()
  const [edit, toggle] = useState(false)
  const [error, fail] = useState('')
  const company = item.investor_kind === 'own_company'
  const [journal, expand] = useState(company)
  async function archive() {
    try {
      await api(path + '/' + item.id + '/archive', { archived: !item.archived_at }, 'PUT')
      reload()
    } catch (e) { fail(message(e)) }
  }
  return <section className="card padded finance-card">
    <div className="line">
      <div className="identity">{company ? <Building2 /> : <UserRound />}
        <div><h2>{item.name}</h2><small>{company ? 'Собственные средства' : [item.full_name, item.phone].filter(Boolean).join(' · ')}</small></div>
      </div>
      <div className="actions">
        {can('sales.cash') && <button aria-expanded={journal} onClick={() => expand(!journal)}>{journal ? 'Скрыть операции' : 'Операции'}</button>}
        {!company && !item.archived_at && <button onClick={() => toggle(!edit)}>Изменить долю</button>}
        {!company && <button onClick={archive}>{item.archived_at ? 'Восстановить' : 'В архив'}</button>}
      </div>
    </div>
    <div className="finance-grid">
      <div><small>В кассе</small><b>{money(item.balance)}</b></div>
      <div><small>Вложенный капитал</small><b>{money(item.capital)}</b></div>
      <div><small>Выплачено прибыли</small><b>{money(item.profit)}</b></div>
      {!company && <div><small>Инвестору / компании</small><b>{item.percent === null ? 'Доля не задана' :
        percent(item.percent) + ' / ' + percent(100 - item.percent)}</b></div>}
    </div>
    {edit && <InvestorForm investor={item} cancel={() => toggle(false)} />}
    {!company && <ShareHistory item={item} />}
    {journal && can('sales.cash') && <Page route="cash" data={{ investor: item.id }}><Cash budget={budget} investor={item.id} account={item.account_id} archived={!!item.archived_at} /></Page>}
    <Page route="investor.actions" data={item} />
    {error && <p role="alert">{error}</p>}
  </section>
}

export function Investors({ query }: { query: URLSearchParams }) {
  const { can } = useWorkspace()
  const action = query.get('action')
  const operation = cashActions.find(([code]) => code === action)
  if (action === 'share' || (operation && can('sales.cash'))) {
    return <FinanceAction operation={operation} />
  }
  return <FinancePage query={query} />
}

function FinanceAction({ operation }: { operation?: typeof cashActions[number] }) {
  const { revision } = useWorkspace()
  const [selected, choose] = useState<Investor>()
  const [q, search] = useSavedSearch('finance-action')
  const code = operation?.[0]
  const withdrawal = code === 'budget_withdrawal'
  const { data, more } = usePagedApi<ListPage<Investor> & { company: Investor | null }>(
    path + '?' + new URLSearchParams({ companyOnly: String(withdrawal), search: q.trim() }), revision,
  )
  const company = data?.company
  const budget = company?.budget
  const cancel = () => { location.hash = 'overview' }
  const showCompany = company && code && !['capital_return', 'profit_payout'].includes(code)
    && company.name.toLowerCase().includes(q.trim().toLowerCase())
  return <div className="finance-stack">
    <a className="back" href="#overview">← На главную</a>
    <Title>{operation?.[1] ?? 'Изменить долю инвестора'}</Title>
    {withdrawal ? !data ? more : budget ? <>
      <div className="finance-grid"><div><small>В бюджете компании</small><b>{money(budget.balance)}</b></div></div>
      <CashForm operation={code} investor="" account={budget.id} budget={budget.id} cancel={cancel} />
    </> : <p role="alert">Бюджет компании недоступен</p> : selected ? <>
      <section className="card padded finance-card">
        <div className="line"><h2>{selected.name}</h2><button onClick={() => choose(undefined)}>Изменить</button></div>
        <small>В кассе · {money(selected.balance)}</small>
        {!code && <InvestorForm investor={selected} cancel={cancel} />}
      </section>
      {code && budget && <CashForm operation={code} investor={selected.id} account={selected.account_id} budget={budget.id} cancel={cancel} />}
      {code && !budget && <p role="alert">Бюджет компании недоступен</p>}
    </> : <section className="card padded finance-card">
      <h2>{code ? 'Выберите кассу' : 'Выберите инвестора'}</h2>
      <input type="search" aria-label="Поиск инвестора" placeholder="Имя или телефон" value={q} onChange={e => search(e.target.value)} />
      {data && !showCompany && !data.total && <small>Ничего не найдено</small>}
      {data && <div className="finance-grid">
        {[...(showCompany && company ? [company] : []), ...data.items].map(item =>
          <button key={item.id} className="account-card" onClick={() => choose(item)}>
            <div>{item.name}<small>{item.phone}</small><b>{money(item.balance)}</b></div>
          </button>)}
      </div>}
      {more}
    </section>}
  </div>
}

function FinancePage({ query }: { query: URLSearchParams }) {
  const target = query.get('id') || ''
  const { revision, can } = useWorkspace()
  const [archive, show] = useState(query.get('archived') === 'true')
  const [add, open] = useState(query.get('action') === 'new' && can('people.read') && can('people.manage'))
  const [q, search] = useSavedSearch('investors')
  const [section, select] = useState(target || add || query.get('section') === 'investors' ? 'investors'
    : query.get('section') === 'budget' && can('sales.cash') ? 'budget' : 'company')
  const term = q.trim()
  const { data, more } = usePagedApi<ListPage<Investor> & { company: Investor | null }>(
    path + '?' + new URLSearchParams({ companyOnly: String(section !== 'investors'),
      archived: String(archive), search: target ? '' : term, id: target }), revision,
  )
  const company = data?.company
  const budget = company?.budget
  const items = data?.items ?? []
  if (target) return <div className="finance-stack">
    <a className="back" href="#overview">← На главную</a>
    {!data ? more : items[0] ? <InvestorCard item={items[0]} budget={budget?.id ?? ''} /> : <p>Инвестор не найден</p>}
  </div>
  return <>
    <Title actions={section === 'investors' && !add && (
      <button className="primary" onClick={() => { show(false); open(true) }}>
        <Plus />Добавить инвестора
      </button>
    )}>Финансы</Title>
    <div className="finance-stack">
      <div className="finance-tabs" role="group" aria-label="Разделы финансов">
        <Page route="finance.tabs" data={{ section, select }}>
          <button aria-pressed={section === 'company'} onClick={() => select('company')}><Building2 />Компания</button>
          <button aria-pressed={section === 'investors'} onClick={() => select('investors')}><UsersRound />Инвесторы</button>
          {can('sales.cash') && <button aria-pressed={section === 'budget'} onClick={() => select('budget')}><Wallet />Бюджет</button>}
        </Page>
      </div>
      {!data && section !== 'investors' ? more : section === 'company' ? (
        company ? <InvestorCard item={company} budget={budget?.id ?? ''} /> : <p>Счёт компании не найден</p>
      ) : section === 'budget' ? (
        budget && can('sales.cash') && <section className="card padded finance-card">
          <h2>Бюджет компании</h2>
          <div className="finance-grid budget-totals">
            <div><small><Wallet />Доступно на расходы</small><b>{money(budget.balance)}</b></div>
            <div><small><ArrowDownLeft />Поступления</small><b>{money(budget.income)}</b></div>
            <div><small><ArrowUpRight />Расходы</small><b>{money(budget.expenses)}</b></div>
          </div>
          <Cash investor="" account={budget.id} budget={budget.id} archived={false} />
        </section>
      ) : <>
        {add && <section className="card padded finance-card"><h2>Новый инвестор</h2><InvestorForm cancel={() => open(false)} /></section>}
        <div className="line">
          <div className="actions">
            <button aria-pressed={!archive} onClick={() => show(false)}>Действующие</button>
            <button aria-pressed={archive} onClick={() => show(true)}>Архив</button>
          </div>
          <div className="finance-search">
            <Search aria-hidden="true" />
            <input type="search" aria-label="Поиск инвестора" placeholder="Имя или телефон" value={q} onChange={e => search(e.target.value)} />
          </div>
        </div>
        {!data ? null : items.length ? items.map(item =>
          <InvestorCard budget={budget?.id ?? ''} item={item} key={item.id} />) :
          <p className="card padded">{term ? 'Инвесторы не найдены' : archive ? 'Архив пуст' : 'Инвесторов пока нет'}</p>}
        {more}
      </>}
    </div>
  </>
}
