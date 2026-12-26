import { useState } from 'react'
import { api, date, message, money } from './api'
import { useWorkspace } from './model'
import type { Contract } from './Sales'
import type { scheduleRows } from './schedule-rows'

export function Related({ sale }: { sale: Contract }) {
  return (
    <section className="card padded">
      <h2>Другие договоры клиента</h2>
      {!sale.related.length && <small>Других договоров нет</small>}
      {sale.related.map(r => (
        <a className="deal-related" href={'#sales/' + r.id} key={r.id}>
          <b>№{r.number} · {date(r.signed)}</b>
          <span className={'contract-status' + (r.overdue ? ' late' : '')}>
            {!r.balance ? 'Закрыт' : r.overdue ? 'Просрочен' : 'Активный'}
          </span>
        </a>
      ))}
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
  return (
    <>
      <section className="card padded">
        <h2>Полученные платежи</h2>
        {!sale.payments.length ? <small>Оплат пока нет</small> : (
          <table className="deal-table">
            <thead><tr><th>Дата</th><th>Сумма</th><th>Способ оплаты</th><th>Платёж принял</th><th>Заметка</th></tr></thead>
            <tbody>{sale.payments.map(p => (
              <tr key={p.recorded_at}>
                <td data-label="Дата">{date(p.paid_on)}</td>
                <td data-label="Сумма">{money(p.amount)}{p.is_initial && <small>Аванс</small>}</td>
                <td data-label="Способ оплаты">{methods[p.method] || 'Не указан'}</td>
                <td data-label="Платёж принял">{actor(p.author)}</td>
                <td data-label="Заметка">{p.note || '—'}</td>
              </tr>
            ))}</tbody>
          </table>
        )}
      </section>
      <section className="card padded">
        <h2>График платежей</h2>
        <table className="deal-table">
          <thead><tr><th>Примечание</th><th>Дата</th><th>Сумма</th><th>Заметка</th></tr></thead>
          <tbody>{rows.map(row => (
            <tr key={row.num} className={row.days ? 'late' : ''}>
              <td data-label="Примечание">{row.num ? 'Платёж №' + row.num : 'Аванс'}</td>
              <td data-label="Дата">{date(row.due)}</td>
              <td data-label="Сумма">{money(row.amount)}
                {row.days > 0 && <small>Просрочено {money(row.amount - row.covered)}</small>}
              </td>
              <td data-label="Заметка"><ScheduleNote sale={sale} num={row.num} note={row.note} /></td>
            </tr>
          ))}</tbody>
        </table>
      </section>
    </>
  )
}
