import { useState, type FormEvent } from 'react'
import { Plus } from 'lucide-react'
import { api, date, field, message, money, useData } from './api'
import { useWorkspace } from './model'
import { Wait, Page } from './Parts'
import { DateInput } from './DateInput'
import { RublesInput } from './RublesInput'
import { rubles } from './rubles'
import { Reverse } from './CashFields'

type Entry = {
  id: string; title: string; kind: string; amount: number; occurred_on: string
  from_account_id: string | null; to_account_id: string | null; memo: string
  author: string; investor: string | null; contract_id: string | null; number: number
  terminated: boolean; closed: boolean; reversal_of: string | null; reversed_by: string | null
}
type Book = { accounts: { id: string; name: string }[]; investors: { id: string; name: string }[]; items: Entry[]; total: number }
const types = [
  ['investment', 'Инвестиция'],
  ['profit_payout', 'Выплата инвестору с дохода'],
  ['capital_return', 'Выплата инвестору с инвестиции'],
  ['capital_to_budget', 'Вывод в бюджет из инвестиции'],
  ['profit_to_budget', 'Вывод в бюджет из дохода'],
  ['budget_withdrawal', 'Вывод из бюджета'],
] as const
const limit = 30
function CashForm({ budget, investor, account, cancel }: {
  budget: string; investor: string; account: string; cancel: () => void
}) {
  const { reload } = useWorkspace()
  const [key] = useState(() => crypto.randomUUID())
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  const [kind, change] = useState(investor ? 'investment' : 'budget_withdrawal')
  const incoming = kind === 'investment'
  const withdrawal = kind === 'budget_withdrawal'
  const transfer = kind === 'capital_to_budget' || kind === 'profit_to_budget'
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    const d = new FormData(e.currentTarget)
    lock(true)
    fail('')
    try {
      const amount = rubles(field(d, 'amount'))
      if (!amount) throw Error('Укажите сумму больше нуля')
      await api('/sales/cash', {
        kind, amount, from: incoming ? '' : withdrawal ? budget : account, to: incoming ? account : transfer ? budget : '',
        date: field(d, 'date'), investor_id: withdrawal ? '' : investor, memo: field(d, 'memo'),
      }, 'POST', key)
      reload()
      cancel()
    } catch (e) { fail(message(e)) }
    finally { lock(false) }
  }
  return <form className="finance-form card padded" onSubmit={submit}>
    <fieldset disabled={busy}>
      <label>Операция<select value={kind} onChange={e => change(e.target.value)}>
        {types.filter(([code]) => investor || code === 'budget_withdrawal').map(([code, title]) => <option value={code} key={code}>{title}</option>)}
      </select></label>
      {withdrawal && <small>Списание из общего бюджета компании</small>}
        <label>Сумма, ₽<RublesInput name="amount" /></label>
        <label>Дата операции<DateInput name="date" defaultValue={new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })} required /></label>
        <label>Комментарий<input name="memo" maxLength={1000} /></label>
      <div className="actions"><button type="button" onClick={cancel}>Отмена</button>
        <button className="primary">Провести</button></div>
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>
}

export function Cash({ budget, investor, account, archived }: { budget: string; investor: string; account: string; archived: boolean }) {
  const { revision, user } = useWorkspace()
  const [offset, move] = useState(0)
  const [form, show] = useState('')
  const { data, error } = useData<Book>('/sales/cash?' + new URLSearchParams({
    investor, account, offset: String(offset), limit: String(limit),
  }), revision)
  const names = new Map(data?.accounts.map(a => [a.id, a.name]))
  return <>
    {!data ? <Wait error={error} /> : <div className="finance-stack">
      {form && <CashForm budget={budget} investor={investor} account={account}
        cancel={() => { show(''); move(0) }} />}
      <section className="finance-card">
        <div className="line"><h2>Журнал операций · {data.total}</h2>
          {!archived && !form && <button className="primary" onClick={() => show('entry')}><Plus />Операция</button>}
        </div>
        {!data.total && <small>Операций пока нет</small>}
        {data.items.map(o => {
          const payment = ['down_payment', 'installment'].includes(o.kind)
          const sign = o.to_account_id === account ? '+' : '−'
          return <div key={o.id} className="finance-row">
            <div><b>{o.reversal_of && 'Отмена · '}{types.find(([code]) => code === o.kind)?.[1] ?? o.title}</b>
              <small>{date(o.occurred_on)} · {o.author === user.user_id ? 'Вы' : o.author}{o.investor && ' · ' + o.investor}</small>
              {o.contract_id && <a className="finance-link" href={'#sales/' + o.contract_id + (o.terminated ? '?filter=terminated' : '')}>
                Договор №{o.number}{o.terminated && ' · Расторгнут'}</a>}
              {o.memo && <small>{o.memo}</small>}
              {o.reversed_by && <small>Отменено</small>}
              <Page route="cash.entry" data={o} />
            </div>
            <span>{[o.from_account_id, o.to_account_id].filter(Boolean).map(id => names.get(id!)).join(' → ')}</span>
            <div><b className={sign === '+' ? 'income' : ''}>{sign}{money(o.amount)}</b>
              {!o.reversal_of && !o.reversed_by && <Reverse id={o.id} amount={o.amount} paidOn={o.occurred_on}
                payment={payment}
                closed={o.closed && !o.terminated && payment} />}
            </div>
          </div>
        })}
        {data.total > limit && <div className="actions">
          <button disabled={!offset} onClick={() => move(offset - limit)}>Назад</button>
          {offset + 1}–{offset + data.items.length} из {data.total}
          <button disabled={offset + limit >= data.total} onClick={() => move(offset + limit)}>Далее</button>
        </div>}
      </section>
    </div>}
  </>
}
