import { usePagedApi, type ListPage } from './InfiniteList'
import { Reverse } from './CashFields'
import { Page } from './Parts'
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
      <h2>Другие договоры клиента</h2>
      {!related.length && <small>Других договоров нет</small>}
      {related.map(r => (
        <a className="deal-related" href={'#sales/' + r.id} key={r.id}>
          <b>№{r.number} · {date(r.signed)}</b>
          <span className={'contract-status' + (r.overdue ? ' late' : '')}>
            {!r.balance ? 'Закрыт' : r.overdue ? 'Просрочен' : 'Активный'}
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
      <ul className="goods-list" aria-label="Товары договора">
        {sale.items.map((item, i) => (
          <li className="card padded" key={i}>
            <div className="goods-heading">
              <h2>{item.name}</h2>
              <strong>{money(item.sell * item.quantity)}</strong>
            </div>
            <div className="goods-count">{item.quantity} шт. × {money(item.sell)}</div>
            <dl className="goods-breakdown">
              <div><dt>Закупка</dt><dd>{money(item.buy * item.quantity)}</dd></div>
              <div><dt>Надбавка</dt><dd>{money((item.sell - item.buy) * item.quantity)}</dd></div>
            </dl>
          </li>
        ))}
      </ul>
      <aside className="card padded goods-summary">
        <h2>Итого за товары</h2>
        <dl>
          <div><dt>Количество</dt><dd>{sale.items.reduce((n, item) => n + item.quantity, 0)} шт.</dd></div>
          <div><dt>Закупка</dt><dd>{money(sale.cost)}</dd></div>
          <div><dt>Надбавка</dt><dd>{money(sale.total - sale.cost)}</dd></div>
          <div><dt>Сумма</dt><dd>{money(sale.total)}</dd></div>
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
  if (!editing) return <button className="note-link" onClick={() => edit(true)}>{note || 'Добавить'}</button>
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
      <input name="note" aria-label="Заметка к платежу" defaultValue={note} maxLength={1000} />
      {error && <span role="alert">{error}</span>}
      <div className="line"><button disabled={busy}>Сохранить</button>
        <button type="button" onClick={() => edit(false)}>Отмена</button></div>
    </form>
  )
}

const methods: Record<string, string> = { cash: 'Наличными', transfer: 'Переводом', card: 'Карта', other: 'Другое' }

export function PaymentTables({ sale, rows, actor }: {
  sale: Contract
  rows: ReturnType<typeof scheduleRows>
  actor: (id: string) => string
}) {
  const { data, more } = useContractRows(sale, 'payments', sale.payments, sale.payments_total)
  const changes = useContractRows(sale, 'adjustments', sale.adjustments, sale.adjustments_total)
  const adjustments = changes.data?.items ?? sale.adjustments
  const receipts = data?.items ?? sale.payments
  const payments = useColumns('payments')
  const schedule = useColumns('schedule')
  return (
    <>
      <section className="card padded">
        <h2>Полученные платежи</h2>
        {!receipts.length ? <small>Оплат пока нет</small> : (
          <table className="deal-table">
            <thead><tr><th>Дата</th><th>Сумма</th><th>Способ оплаты</th><th>Платёж принял</th><th>Заметка</th>{payments.map(l => <th key={l.route}>{l.column?.label}</th>)}</tr></thead>
            <tbody>{receipts.map(p => (
              <tr key={p.id} className={p.reversed ? 'reversed-payment' : undefined}>
                <td data-label="Дата">{date(p.paid_on)}</td>
                <td data-label="Сумма">{money(p.amount)}{p.is_initial && <small>Аванс</small>}
                  {p.reversed ? <small>Отменён {date(p.reversed.date)} · {actor(p.reversed.author)} · {p.reversed.memo}</small> :
                    <Reverse payment id={p.id} amount={p.amount} paidOn={p.paid_on} closed={!sale.balance && !sale.terminated_at} />}</td>
                <td data-label="Способ оплаты">
                  <Page route="payment.history" data={{ sale, payment: p }}>
                    {p.method_label || methods[p.method] || 'Не указан'}
                  </Page>
                  <small>{p.account}</small>
                </td>
                <td data-label="Платёж принял">{actor(p.author)}</td>
                <td data-label="Заметка">{p.note || '—'}<Page route="payment.actions" data={{ sale, payment: p }} /></td>
                {payments.map(l => <td key={l.route} data-label={l.column?.label}><Page route={l.route} data={{ sale, payment: p }} /></td>)}
              </tr>
            ))}</tbody>
          </table>
        )}
        {more}
      </section>
      {!!adjustments.length && (
        <section className="card padded">
          <h2>Корректировки долга</h2>
          <p>По договору {money(sale.original_total ?? sale.total)} · После изменений {money(sale.total)}</p>
          <table className="deal-table">
            <thead><tr><th>Дата</th><th>Основание</th><th>Платёж</th><th>Изменение</th><th>Сотрудник</th></tr></thead>
            <tbody>{adjustments.map(a => (
              <tr key={a.id}>
                <td data-label="Дата">{new Date(a.changed_at).toLocaleDateString('ru-RU', { timeZone: 'Europe/Moscow' })}</td>
                <td data-label="Основание">{a.reason}</td>
                <td data-label="Платёж">№{a.num}</td>
                <td data-label="Изменение">{a.delta > 0 ? '+' : ''}{money(a.delta)}</td>
                <td data-label="Сотрудник">{actor(a.actor)}</td>
              </tr>
            ))}</tbody>
          </table>
          {changes.more}
        </section>
      )}
      <section className="card padded">
        <h2>График платежей</h2>
        <table className="deal-table">
          <thead><tr><th>Примечание</th><th>Дата</th><th>Сумма</th><th>Заметка</th>{schedule.map(l => <th key={l.route}>{l.column?.label}</th>)}</tr></thead>
          <tbody>{rows.map(row => (
            <tr key={row.num} className={row.days ? 'late' : ''}>
              <td data-label="Примечание">{row.num ? 'Платёж №' + row.num : 'Аванс'}</td>
              <td data-label="Дата">{date(row.due)}{row.original_due && row.original_due !== row.due && <small className="original-due">Было {date(row.original_due)}</small>}</td>
              <td data-label="Сумма">{money(row.amount)}
                {row.original_amount !== undefined && row.original_amount !== row.amount && <small>Было {money(row.original_amount)}</small>}
                {row.covered > 0 && row.num > 0 && <small>Внесено {money(row.covered)}</small>}
                {row.days > 0 && <small>Просрочено {money(row.amount - row.covered)}</small>}
              </td>
              <td data-label="Заметка"><ScheduleNote sale={sale} num={row.num} note={row.note} /></td>
              {schedule.map(l => <td key={l.route} data-label={l.column?.label}><Page route={l.route} data={{ sale, row }} /></td>)}
            </tr>
          ))}</tbody>
        </table>
      </section>
    </>
  )
}
