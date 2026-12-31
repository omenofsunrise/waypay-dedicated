import { useContextMenu } from './useContextMenu'
import { tr } from './terms'
import type { CashAction } from './financeActions'
import { usePagedApi } from './InfiniteList'
import { useState, type FormEvent } from 'react'
import { ArrowDownLeft, ArrowUpRight, ArrowRightLeft, ChevronDown, Plus } from 'lucide-react'
import { api, date, field, message, money } from './api'
import { useWorkspace } from './model'
import { Ui, Page } from './Parts'
import { DateInput } from './DateInput'
import { RublesInput } from './RublesInput'
import { rubles } from './rubles'
import { Reverse } from './CashFields'

export type Entry = {
  id: string; title: string; kind: string; amount: number; occurred_on: string
  from_account_id: string | null; to_account_id: string | null; memo: string
  author: string; investor: string | null; contract_id: string | null; number: number
  terminated: boolean; closed: boolean; reversal_of: string | null; reversed_by: string | null
}
type Book = { accounts: { id: string; name: string }[]; investors: { id: string; name: string }[]; items: Entry[]; total: number }
const types = () => [
  ['investment', tr('cash.investment')],
  ['profit_payout', tr('cash.payout')],
  ['capital_return', tr('cash.return')],
  ['capital_to_budget', tr('cash.to_budget')],
  ['profit_to_budget', tr('cash.profit_to_budget')],
  ['budget_withdrawal', tr('cash.withdrawal')],
] as const
export function CashForm({ budget, investor, account, cancel, operation }: {
  operation?: CashAction
  budget: string; investor: string; account: string; cancel: () => void
}) {
  const { reload } = useWorkspace()
  const [key] = useState(() => crypto.randomUUID())
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  const [kind, change] = useState<string>(operation ?? (investor ? 'investment' : 'budget_withdrawal'))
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
      if (!amount) throw Error(tr('cash.error.amount'))
      await api('/sales/cash', {
        kind, amount, from: incoming ? '' : withdrawal ? budget : account, to: incoming ? account : transfer ? budget : '',
        date: field(d, 'date'), investor_id: withdrawal ? '' : investor, memo: field(d, 'memo'),
      }, 'POST', key)
      reload()
      cancel()
    } catch (e) { fail(message(e)) }
    finally { lock(false) }
  }
  const Icon = incoming ? ArrowDownLeft : transfer ? ArrowRightLeft : ArrowUpRight
  const description = incoming ? tr('cash.incoming')
    : transfer ? tr('cash.transfer')
    : withdrawal ? tr('cash.debit') : tr('cash.payout_help')
  return <form className="cash-entry card padded" onSubmit={submit}>
    <div className="cash-entry-heading">
      <Icon aria-hidden="true" />
      <div>
        <h2>{tr('cash.create')}</h2>
        <small aria-live="polite">{description}</small>
      </div>
    </div>
    <fieldset disabled={busy}>
      <label>{tr('cash.kind')}
        <span className="cash-kind">
          <Ui id="cash.kind">
            <select disabled={!!operation} value={kind} onChange={e => change(e.target.value)}>
              {types().filter(([code]) => investor || code === 'budget_withdrawal').map(([code, title]) =>
                <option value={code} key={code}>{title}</option>)}
            </select>
          </Ui>
          <ChevronDown aria-hidden="true" />
        </span>
      </label>
      <label>{tr('cash.amount')}<Ui id="cash.amount"><RublesInput name="amount" placeholder="0,00" /></Ui></label>
      <label>{tr('cash.date')}<Ui id="cash.date"><DateInput name="date" defaultValue={new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })} required /></Ui></label>
      <label className="cash-memo">{tr('cash.memo')}<Ui id="cash.memo"><input name="memo" maxLength={1000} placeholder={tr('cash.optional')} /></Ui></label>
      <div className="actions">
        <Ui id="cash.cancel"><button type="button" onClick={cancel}>{tr('cash.cancel')}</button></Ui>
        <Ui id="cash.submit"><button className="primary">{busy ? tr('cash.submitting') : tr('cash.submit')}</button></Ui>
      </div>
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>
}

export function Cash({ budget, investor, account, archived }: { budget: string; investor: string; account: string; archived: boolean }) {
  const menu = useContextMenu('cash')
  const { revision, user } = useWorkspace()
  const [form, show] = useState('')
  const { data, more } = usePagedApi<Book>('/sales/cash?' + new URLSearchParams({ investor, account }), revision)
  const names = new Map(data?.accounts.map(a => [a.id, a.name]))
  return <>
    {!data ? more : <div className="finance-stack">
      {form && <CashForm budget={budget} investor={investor} account={account}
        cancel={() => show('')} />}
      <Ui id="cash.journal">
        <section className="finance-card">
          <div className="line"><h2>{tr('cash.journal')} {data.total}</h2>
            {!archived && !form && <Ui id="cash.create"><button className="primary" onClick={() => show('entry')}><Plus />{tr('cash.entry')}</button></Ui>}
          </div>
          {!data.total && <small>{tr('cash.empty')}</small>}
          {data.items.map(o => {
            const payment = ['down_payment', 'installment'].includes(o.kind)
            const sign = o.to_account_id === account ? '+' : '−'
            const actions = menu(o, date(o.occurred_on) + ' · ' + sign + money(o.amount))
            return <div key={o.id} className="finance-row" onContextMenu={actions.context}>
              <div><b>{o.reversal_of && (tr('cash.reversal') + " ")}{types().find(([code]) => code === o.kind)?.[1] ?? o.title}</b>
                <small>{date(o.occurred_on)} · {o.author === user.user_id ? tr('cash.author') : o.author}{o.investor && ' · ' + o.investor}</small>
                {o.contract_id && <a className="finance-link" href={'#sales/' + o.contract_id + (o.terminated ? '?filter=terminated' : '')}>
                  {tr('cash.contract')}{o.number}{o.terminated && (" " + tr('cash.terminated'))}</a>}
                {o.memo && <small>{o.memo}</small>}
                {o.reversed_by && <small>{tr('cash.reversed')}</small>}
                <Page route="cash.entry" data={o} />
              </div>
              <span>{[o.from_account_id, o.to_account_id].filter(Boolean).map(id => names.get(id!)).join(' → ')}</span>
              <div><b className={sign === '+' ? 'income' : ''}>{sign}{money(o.amount)}</b>
                {actions.button}
                {!o.reversal_of && !o.reversed_by && <Reverse id={o.id} amount={o.amount} paidOn={o.occurred_on}
                  payment={payment}
                  closed={o.closed && !o.terminated && payment} />}
              </div>
            </div>
          })}
          {more}
        </section>
      </Ui>
    </div>}
  </>
}
