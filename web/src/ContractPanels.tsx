import { useContextMenu } from './useContextMenu'
import { tr, locale } from './terms'
import { usePagedApi, type ListPage } from './InfiniteList'
import { Reverse } from './CashFields'
import { Ui, Page } from './Parts'
import { useState } from 'react'
import { api, date, message, money } from './api'
import { useColumns, useWorkspace } from './model'
import type { Contract } from './Sales'
import type { scheduleRows } from './schedule-rows'

function useContractRows<T>(sale: Contract, collection: 'payments' | 'related' | 'adjustments', items: T[], total: number) {
  const { revision } = useWorkspace()
  const path = '/sales/' + sale.id + '?collection=' + collection + (sale.terminated_at ? '&filter=terminated' : '')
  return usePagedApi<ListPage<T>>(path, revision, 30, { items, total })
}

export function Related({ sale }: { sale: Contract }) {
  const { data, more } = useContractRows(sale, 'related', sale.related, sale.related_total)
  const related = data?.items ?? sale.related
  return (
    <section className="card padded">
      <h2>{tr('payment.related')}</h2>
      {!related.length && <small>{tr('payment.no_related')}</small>}
      {related.map(r => (
        <a className="deal-related" href={'#sales/' + r.id} key={r.id}>
          <b>№{r.number} · {date(r.signed)}</b>
          <span className={'contract-status' + (r.overdue ? ' late' : '')}>
            {!r.balance ? tr('contract.closed') : r.overdue ? tr('contract.overdue') : tr('contract.active')}
          </span>
        </a>
      ))}
      {more}
    </section>
  )
}

export function Goods({ sale }: { sale: Contract }) {
  return (
    <div className="deal-goods">
      <ul className="goods-list" aria-label={tr('goods.title')}>
        {sale.items.map((item, i) => (
          <li className="card padded" key={i}>
            <div className="goods-heading">
              <h2>{item.name}</h2>
              <strong>{money(item.sell * item.quantity)}</strong>
            </div>
            <div className="goods-count">{item.quantity} {tr('goods.unit')} {money(item.sell)}</div>
            <dl className="goods-breakdown">
              <div><dt>{tr('goods.buy')}</dt><dd>{money(item.buy * item.quantity)}</dd></div>
              <div><dt>{tr('goods.markup')}</dt><dd>{money((item.sell - item.buy) * item.quantity)}</dd></div>
            </dl>
          </li>
        ))}
      </ul>
      <aside className="card padded goods-summary">
        <h2>{tr('goods.total')}</h2>
        <dl>
          <div><dt>{tr('goods.quantity')}</dt><dd>{sale.items.reduce((n, item) => n + item.quantity, 0)} {tr('goods.pieces')}</dd></div>
          <div><dt>{tr('goods.buy')}</dt><dd>{money(sale.cost)}</dd></div>
          <div><dt>{tr('goods.markup')}</dt><dd>{money(sale.total - sale.cost)}</dd></div>
          <div><dt>{tr('payment.amount')}</dt><dd>{money(sale.total)}</dd></div>
        </dl>
      </aside>
    </div>
  )
}

function ScheduleNote({ sale, num, note }: { sale: Contract; num: number; note: string }) {
  const { can, reload } = useWorkspace()
  const [editing, edit] = useState(false)
  const [error, fail] = useState('')
  const [busy, setBusy] = useState(false)
  if (sale.terminated_at || !can('sales.pay')) return note || '—'
  if (!editing) return <Ui id="schedule.edit_note"><button className="note-link" onClick={() => edit(true)}>{note || tr('schedule.add')}</button></Ui>
  return (
    <form onSubmit={async e => {
      e.preventDefault()
      const text = new FormData(e.currentTarget).get('note')
      setBusy(true)
      try {
        await api('/sales/' + sale.id + '/schedule-note', { num, note: String(text).trim() }, 'PUT')
        reload()
        edit(false)
      } catch (e) {
        fail(message(e))
      } finally {
        setBusy(false)
      }
    }}>
      <Ui id="schedule.note"><input name="note" aria-label={tr('schedule.note')} defaultValue={note} maxLength={1000} /></Ui>
      {error && <span role="alert">{error}</span>}
      <div className="line"><Ui id="schedule.save_note"><button disabled={busy}>{tr('schedule.save')}</button></Ui>
        <Ui id="schedule.cancel_note"><button type="button" onClick={() => edit(false)}>{tr('schedule.cancel')}</button></Ui></div>
    </form>
  )
}

const methods: Record<string, string> = { get cash() { return tr('payment.method.cash') }, get transfer() { return tr('payment.method.transfer') }, get card() { return tr('payment.method.card') }, get other() { return tr('payment.method.other') } }

export function PaymentTables({ sale, rows, actor }: {
  sale: Contract
  rows: ReturnType<typeof scheduleRows>
  actor: (id: string) => string
}) {
  const { data, more } = useContractRows(sale, 'payments', sale.payments, sale.payments_total)
  const changes = useContractRows(sale, 'adjustments', sale.adjustments, sale.adjustments_total)
  const adjustments = changes.data?.items ?? sale.adjustments
  const receipts = data?.items ?? sale.payments
  const menu = useContextMenu('payment')
  const payments = useColumns('payments')
  const schedule = useColumns('schedule')
  return (
    <>
      <section className="card padded">
        <h2>{tr('payment.history.title')}</h2>
        {!receipts.length ? <small>{tr('payment.history.empty')}</small> : (
          <Ui id="contract.table.payments" data={sale}>
            <table className="deal-table">
              <thead><tr><th>{tr('payment.date')}</th><th>{tr('payment.amount')}</th><th>{tr('payment.method')}</th><th>{tr('payment.author')}</th><th>{tr('payment.note')}</th>{payments.map(l => <th key={l.route}>{l.column?.label}</th>)}</tr></thead>
              <tbody>{receipts.map(p => {
                const actions = menu({ sale, payment: p }, date(p.paid_on) + ' · ' + money(p.amount))
                return <tr onContextMenu={actions.context} key={p.id} className={p.reversed ? 'reversed-payment' : undefined}>
                  <td data-label={tr('payment.date')}>{date(p.paid_on)}</td>
                  <td data-label={tr('payment.amount')}>{money(p.amount)}{p.is_initial && <small>{tr('payment.advance')}</small>}
                    {p.reversed ? <small>{tr('payment.reversed')} {date(p.reversed.date)} · {actor(p.reversed.author)} · {p.reversed.memo}</small> :
                      <Reverse payment id={p.id} amount={p.amount} paidOn={p.paid_on} closed={!sale.balance && !sale.terminated_at} />}</td>
                  <td data-label={tr('payment.method')}>
                    <Page route="payment.history" data={{ sale, payment: p }}>
                      {methods[p.method] || p.method_label || tr('payment.method.unknown')}
                    </Page>
                    <small>{p.account}</small>
                  </td>
                  <td data-label={tr('payment.author')}>{actor(p.author)}</td>
                  <td data-label={tr('payment.note')}>{p.note || '—'}<Page route="payment.actions" data={{ sale, payment: p }} />{actions.button}</td>
                  {payments.map(l => <td key={l.route} data-label={l.column?.label}><Page route={l.route} data={{ sale, payment: p }} /></td>)}
                </tr>
              })}</tbody>
            </table>
          </Ui>
        )}
        {more}
      </section>
      {!!adjustments.length && (
        <section className="card padded">
          <h2>{tr('adjustment.title')}</h2>
          <p>{tr('adjustment.before')} {money(sale.original_total ?? sale.total)} {tr('adjustment.after')} {money(sale.total)}</p>
          <Ui id="contract.table.adjustments" data={sale}>
            <table className="deal-table">
              <thead><tr><th>{tr('payment.date')}</th><th>{tr('adjustment.reason')}</th><th>{tr('adjustment.payment')}</th><th>{tr('adjustment.delta')}</th><th>{tr('adjustment.actor')}</th></tr></thead>
              <tbody>{adjustments.map(a => (
                <tr key={a.id}>
                  <td data-label={tr('payment.date')}>{new Date(a.changed_at).toLocaleDateString(locale, { timeZone: 'Europe/Moscow' })}</td>
                  <td data-label={tr('adjustment.reason')}>{a.reason}</td>
                  <td data-label={tr('adjustment.payment')}>№{a.num}</td>
                  <td data-label={tr('adjustment.delta')}>{a.delta > 0 ? '+' : ''}{money(a.delta)}</td>
                  <td data-label={tr('adjustment.actor')}>{actor(a.actor)}</td>
                </tr>
              ))}</tbody>
            </table>
          </Ui>
          {changes.more}
        </section>
      )}
      <section className="card padded">
        <h2>{tr('schedule.title')}</h2>
        <Ui id="contract.table.schedule" data={sale}>
          <table className="deal-table">
            <thead><tr><th>{tr('schedule.description')}</th><th>{tr('payment.date')}</th><th>{tr('payment.amount')}</th><th>{tr('payment.note')}</th>{schedule.map(l => <th key={l.route}>{l.column?.label}</th>)}</tr></thead>
            <tbody>{rows.map(row => (
              <tr key={row.num} className={row.days ? 'late' : ''}>
                <td data-label={tr('schedule.description')}>{row.num ? tr('schedule.payment') + row.num : tr('payment.advance')}</td>
                <td data-label={tr('payment.date')}>{date(row.due)}{row.original_due && row.original_due !== row.due && <small className="original-due">{tr('schedule.original')} {date(row.original_due)}</small>}</td>
                <td data-label={tr('payment.amount')}>{money(row.amount)}
                  {row.original_amount !== undefined && row.original_amount !== row.amount && <small>{tr('schedule.original')} {money(row.original_amount)}</small>}
                  {row.covered > 0 && row.num > 0 && <small>{tr('schedule.covered')} {money(row.covered)}</small>}
                  {row.days > 0 && <small>{tr('schedule.overdue')} {money(row.amount - row.covered)}</small>}
                </td>
                <td data-label={tr('payment.note')}><ScheduleNote sale={sale} num={row.num} note={row.note} /></td>
                {schedule.map(l => <td key={l.route} data-label={l.column?.label}><Page route={l.route} data={{ sale, row }} /></td>)}
              </tr>
            ))}</tbody>
          </table>
        </Ui>
      </section>
    </>
  )
}
