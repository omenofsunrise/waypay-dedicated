import { Cash } from './Cash'
import { editName, editPhone, namePattern, phonePattern } from './client-input'
import { RublesInput } from './RublesInput'
import { rubles } from './rubles'
import { useState, type FormEvent } from 'react'
import { Building2, Plus, UserRound } from 'lucide-react'
import { api, date, field, message, money, useData } from './api'
import { useWorkspace } from './model'
import { Title, Wait, Page } from './Parts'
import { DateInput } from './DateInput'

type Investor = {
  id: string; account_id: string; balance: number; phone?: string; nickname: string; name: string; full_name?: string; investor_kind: string
  archived_at?: string; capital: number; profit: number; percent: number | null
  budget: { id: string; balance: number; income: number; expenses: number } | null
  history: { date: string; percent: number; actor: string }[]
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
        <label>Фамилия<input name="last_name" pattern={namePattern} onInput={e => editName(e.currentTarget)} required /></label>
        <label>Имя<input name="first_name" pattern={namePattern} onInput={e => editName(e.currentTarget)} required /></label>
        <label>Отчество<input name="middle_name" pattern={namePattern} onInput={e => editName(e.currentTarget)} /></label>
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

function InvestorCard({ item, budget }: { item: Investor; budget: string }) {
  const { reload, can, user } = useWorkspace()
  const [edit, toggle] = useState(false)
  const [error, fail] = useState('')
  const [journal, expand] = useState(false)
  const company = item.investor_kind === 'own_company'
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
    {!company && <details><summary>История долей · {item.history.length}</summary>
      {item.history.map(row => <div className="finance-row" key={row.date}>
        <span>С {date(row.date)}</span><span>{row.actor === user.user_id ? 'Вы' : row.actor}</span><b>{percent(row.percent)}</b>
      </div>)}
    </details>}
    {journal && <Page route="cash" data={{ investor: item.id }}><Cash budget={budget} investor={item.id} account={item.account_id} archived={!!item.archived_at} /></Page>}
    <Page route="investor.actions" data={item} />
    {error && <p role="alert">{error}</p>}
  </section>
}

export function Investors() {
  const { revision, can } = useWorkspace()
  const { data, error } = useData<Investor[]>(path, revision)
  const [archive, show] = useState(false)
  const [add, open] = useState(false)
  const [q, search] = useState('')
  const budget = data?.find(i => i.budget)?.budget
  const [journal, expand] = useState(false)
  const items = data?.filter(i => !!i.archived_at === archive &&
    (i.name + ' ' + (i.full_name ?? '')).toLowerCase().includes(q.trim().toLowerCase()))
  return <>
    <Title actions={<button className="primary" onClick={() => { show(false); open(true); search('') }}>
      <Plus />Добавить инвестора</button>}>Инвесторы</Title>
    <div className="finance-stack">
      {budget && can('sales.cash') && !archive && <section className="card padded finance-card">
        <div className="line"><h2>Бюджет компании</h2>
          <button aria-expanded={journal} onClick={() => expand(!journal)}>{journal ? 'Скрыть операции' : 'Операции'}</button>
        </div>
        <div className="finance-grid">
          <div><small>Доступно на расходы</small><b>{money(budget.balance)}</b></div>
          <div><small>Поступило в бюджет</small><b>{money(budget.income)}</b></div>
          <div><small>Расходы</small><b>{money(budget.expenses)}</b></div>
        </div>
        {journal && <Cash investor="" account={budget.id} budget={budget.id} archived={false} />}
      </section>}
      {add && <section className="card padded"><InvestorForm cancel={() => open(false)} /></section>}
      <div className="line">
        <div className="actions">
          <button aria-pressed={!archive} onClick={() => show(false)}>Действующие</button>
          <button aria-pressed={archive} onClick={() => show(true)}>Архив</button>
        </div>
        <input aria-label="Поиск инвестора" placeholder="Найти инвестора" value={q} onChange={e => search(e.target.value)} />
      </div>
      {!items ? <Wait error={error} /> : items.length ? items.map(item =>
        <InvestorCard budget={budget?.id ?? ''} item={item} key={item.id} />) : <p className="card padded">Инвесторов пока нет</p>}
    </div>
  </>
}
