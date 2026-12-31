import { InvestorReport } from './InvestorReport'
import { useContextMenu } from './useContextMenu'
import { tr, locale } from './terms'
import { useSavedSearch } from './useSavedSearch'
import { usePagedApi, type ListPage } from './InfiniteList'
import { NameInput } from './NameInput'
import { Cash, CashForm } from './Cash'
import { cashActions } from './financeActions'
import { editPhone, phonePattern } from './client-input'
import { RublesInput } from './RublesInput'
import { rubles } from './rubles'
import { useState, type FormEvent } from 'react'
import { ChartColumn, Building2, Plus, UserRound, UsersRound, Wallet, Search, ArrowDownLeft, ArrowUpRight } from 'lucide-react'
import { api, date, field, message, money } from './api'
import { useWorkspace } from './model'
import { Ui, Title, Page } from './Parts'
import { DateInput } from './DateInput'

export type Investor = {
  id: string; account_id: string; balance: number; phone?: string; nickname: string; name: string; full_name?: string; investor_kind: string
  archived_at?: string; capital: number; profit: number; percent: number | null
  budget: { id: string; balance: number; income: number; expenses: number } | null
  history_total: number
}
const path = '/sales/investors'
const today = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })
const percent = (n: number) => n.toLocaleString(locale, { maximumFractionDigits: 8 }) + ' %'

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
        if (!investment) throw Error(tr('investor.error.amount'))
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
        <label>{tr('investor.nickname')}<Ui id="investor.nickname"><input name="nickname" required maxLength={120} /></Ui></label>
        <label>{tr('investor.last_name')}<Ui id="investor.last_name"><NameInput name="last_name" /></Ui></label>
        <label>{tr('investor.first_name')}<Ui id="investor.first_name"><NameInput name="first_name" /></Ui></label>
        <label>{tr('investor.middle_name')}<Ui id="investor.middle_name"><NameInput name="middle_name" /></Ui></label>
        <label>{tr('investor.phone')}<Ui id="investor.phone"><input name="phone" type="tel" required pattern={phonePattern} placeholder="+7 (___) ___-__-__"
          value={phone} onChange={e => { editPhone(e.currentTarget, phone); setPhone(e.currentTarget.value) }} /></Ui></label>
      </>}
      <label>{tr('investor.percent')}
        <Ui id="investor.percent">
          <input name="percent" inputMode="decimal" placeholder="0–100" required
            value={sharePercent} pattern="([0-9]{1,2}([.,][0-9]{1,8})?|100([.,]0{1,8})?)"
            onChange={e => {
              const value = e.currentTarget.value
              if (/^(?:[0-9]{1,2}(?:[.,][0-9]{0,8})?|100(?:[.,]0{0,8})?)?$/.test(value)) {
                setSharePercent(value)
              }
            }} />
        </Ui>
      </label>
      {!investor && <label>{tr('investor.investment')}<Ui id="investor.investment"><RublesInput name="investment" /></Ui></label>}
      <label>{investor ? tr('investor.share_date') : tr('investor.date')}<Ui id="investor.date"><DateInput name="date" defaultValue={today()} required /></Ui></label>
      <div className="actions">
        <Ui id="investor.cancel"><button type="button" onClick={cancel}>{tr('investor.cancel')}</button></Ui>
        <Ui id="investor.save"><button className="primary">{tr('investor.save')}</button></Ui>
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
  return <Ui id="investor.history" data={item}><details onToggle={event => setExpanded(event.currentTarget.open)}>
    <summary>{tr('investor.history')} {item.history_total}</summary>
    {data?.items.map(row => <div className="finance-row" key={row.date}>
      <span>{tr('investor.from')} {date(row.date)}</span><span>{row.actor === user.user_id ? tr('investor.me') : row.actor}</span><b>{percent(row.percent)}</b>
    </div>)}
    {more}
  </details></Ui>
}

function InvestorCard({ item, budget }: { item: Investor; budget: string }) {
  const { reload, can } = useWorkspace()
  const [edit, toggle] = useState(false)
  const [error, fail] = useState('')
  const menu = useContextMenu('investor')
  const actions = menu(item, item.name)
  const company = item.investor_kind === 'own_company'
  const [journal, expand] = useState(company)
  async function archive() {
    try {
      await api(path + '/' + item.id + '/archive', { archived: !item.archived_at }, 'PUT')
      reload()
    } catch (e) { fail(message(e)) }
  }
  return <section className="card padded finance-card">
    <div className="line" onContextMenu={actions.context}>
      <div className="identity">{company ? <Building2 /> : <UserRound />}
        <div><h2>{item.name}</h2><small>{company ? tr('investor.own') : [item.full_name, item.phone].filter(Boolean).join(' · ')}</small></div>
      </div>
      <div className="actions">
        {actions.button}
        <Ui id="investor.report" data={item}>
          <a className="primary" href={'#investors?report='+item.id}><ChartColumn />{tr('report.open')}</a>
        </Ui>
        {can('sales.cash') && <Ui id="investor.journal" data={item}><button aria-expanded={journal} onClick={() => expand(!journal)}>{journal ? tr('investor.hide') : tr('investor.journal')}</button></Ui>}
        {!company && !item.archived_at && <Ui id="investor.share" data={item}><button onClick={() => toggle(!edit)}>{tr('investor.share')}</button></Ui>}
        {!company && <Ui id="investor.archive" data={item}><button onClick={archive}>{item.archived_at ? tr('investor.restore') : tr('investor.archive')}</button></Ui>}
      </div>
    </div>
    <div className="finance-grid" onContextMenu={actions.context}>
      <div><small>{tr('investor.balance')}</small><b>{money(item.balance)}</b></div>
      <div><small>{tr('investor.capital')}</small><b>{money(item.capital)}</b></div>
      <div><small>{tr('investor.profit')}</small><b>{money(item.profit)}</b></div>
      {!company && <div><small>{tr('investor.ratio')}</small><b>{item.percent === null ? tr('investor.no_share') :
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
  const report = query.get('report')
  if (report) return <InvestorReport key={report} id={report} />
  const action = query.get('action')
  const operation = cashActions().find(([code]) => code === action)
  if (action === 'share' || (operation && can('sales.cash'))) {
    return <FinanceAction operation={operation} />
  }
  return <FinancePage query={query} />
}

function FinanceAction({ operation }: { operation?: ReturnType<typeof cashActions>[number] }) {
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
    <a className="back" href="#overview">{tr('investor.home')}</a>
    <Title>{operation?.[1] ?? tr('investor.share_title')}</Title>
    {withdrawal ? !data ? more : budget ? <>
      <div className="finance-grid"><div><small>{tr('budget.balance')}</small><b>{money(budget.balance)}</b></div></div>
      <CashForm operation={code} investor="" account={budget.id} budget={budget.id} cancel={cancel} />
    </> : <p role="alert">{tr('budget.error')}</p> : selected ? <>
      <section className="card padded finance-card">
        <div className="line"><h2>{selected.name}</h2><Ui id="finance.change_account"><button onClick={() => choose(undefined)}>{tr('investor.change')}</button></Ui></div>
        <small>{tr('investor.available')} {money(selected.balance)}</small>
        {!code && <InvestorForm investor={selected} cancel={cancel} />}
      </section>
      {code && budget && <CashForm operation={code} investor={selected.id} account={selected.account_id} budget={budget.id} cancel={cancel} />}
      {code && !budget && <p role="alert">{tr('budget.error')}</p>}
    </> : <section className="card padded finance-card">
      <h2>{code ? tr('investor.account') : tr('investor.choose')}</h2>
      <Ui id="finance.account_search"><input type="search" aria-label={tr('investor.search')} placeholder={tr('investor.placeholder')} value={q} onChange={e => search(e.target.value)} /></Ui>
      {data && !showCompany && !data.total && <small>{tr('investor.not_found')}</small>}
      {data && <div className="finance-grid">
        {[...(showCompany && company ? [company] : []), ...data.items].map(item =>
          <Ui key={item.id} id="finance.account" data={item}>
            <button className="account-card" onClick={() => choose(item)}>
              <div>{item.name}<small>{item.phone}</small><b>{money(item.balance)}</b></div>
            </button>
          </Ui>)}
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
    <a className="back" href="#overview">{tr('investor.home')}</a>
    {!data ? more : items[0] ? <InvestorCard item={items[0]} budget={budget?.id ?? ''} /> : <p>{tr('investor.missing')}</p>}
  </div>
  return <>
    <Title actions={section === 'investors' && !add && (
      <Ui id="finance.add_investor">
        <button className="primary" onClick={() => { show(false); open(true) }}>
          <Plus />{tr('investor.add')}
        </button>
      </Ui>
    )}>{tr('finance.title')}</Title>
    <div className="finance-stack">
      <div className="finance-tabs" role="group" aria-label={tr('finance.tabs')}>
        <Page route="finance.tabs" data={{ section, select }}>
          <Ui id="finance.tab.company"><button aria-pressed={section === 'company'} onClick={() => select('company')}><Building2 />{tr('finance.tab.company')}</button></Ui>
          <Ui id="finance.tab.investors"><button aria-pressed={section === 'investors'} onClick={() => select('investors')}><UsersRound />{tr('finance.tab.investors')}</button></Ui>
          {can('sales.cash') && <Ui id="finance.tab.budget"><button aria-pressed={section === 'budget'} onClick={() => select('budget')}><Wallet />{tr('finance.tab.budget')}</button></Ui>}
        </Page>
      </div>
      {!data && section !== 'investors' ? more : section === 'company' ? (
        company ? <InvestorCard item={company} budget={budget?.id ?? ''} /> : <p>{tr('finance.missing')}</p>
      ) : section === 'budget' ? (
        budget && can('sales.cash') && <section className="card padded finance-card">
          <h2>{tr('budget.title')}</h2>
          <div className="finance-grid budget-totals">
            <div><small><Wallet />{tr('budget.available')}</small><b>{money(budget.balance)}</b></div>
            <div><small><ArrowDownLeft />{tr('budget.income')}</small><b>{money(budget.income)}</b></div>
            <div><small><ArrowUpRight />{tr('budget.expense')}</small><b>{money(budget.expenses)}</b></div>
          </div>
          <Cash investor="" account={budget.id} budget={budget.id} archived={false} />
        </section>
      ) : <>
        {add && <section className="card padded finance-card"><h2>{tr('investor.new')}</h2><InvestorForm cancel={() => open(false)} /></section>}
        <div className="line">
          <div className="actions">
            <Ui id="investor.tab.active"><button aria-pressed={!archive} onClick={() => show(false)}>{tr('investor.tab.active')}</button></Ui>
            <Ui id="investor.tab.archive"><button aria-pressed={archive} onClick={() => show(true)}>{tr('investor.tab.archive')}</button></Ui>
          </div>
          <div className="finance-search">
            <Search aria-hidden="true" />
            <Ui id="investor.search"><input type="search" aria-label={tr('investor.search')} placeholder={tr('investor.placeholder')} value={q} onChange={e => search(e.target.value)} /></Ui>
          </div>
        </div>
        {!data ? null : items.length ? items.map(item =>
          <InvestorCard budget={budget?.id ?? ''} item={item} key={item.id} />) :
          <p className="card padded">{term ? tr('investor.no_match') : archive ? tr('investor.archive_empty') : tr('investor.empty')}</p>}
        {more}
      </>}
    </div>
  </>
}
