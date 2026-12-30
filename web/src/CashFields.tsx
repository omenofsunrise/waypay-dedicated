import { useState, useRef, type FormEvent } from 'react'
import { api, date, field, message, money } from './api'
import { DateInput } from './DateInput'
import { useWorkspace } from './model'
import './cash.css'

const today = () => new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })

export function Reverse({ id, amount, paidOn, closed, payment }: {
  id: string; amount: number; paidOn: string; closed: boolean; payment: boolean
}) {
  const { can, reload } = useWorkspace()
  const dialog = useRef<HTMLDialogElement>(null)
  const [key] = useState(() => crypto.randomUUID())
  const [error, fail] = useState('')
  const [busy, lock] = useState(false)
  if (!can('sales.reverse')) return null
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    const d = new FormData(e.currentTarget)
    lock(true)
    fail('')
    try {
      await api('/sales/cash/' + id + '/reverse', {
        date: field(d, 'date'), memo: field(d, 'memo'), reopen: d.has('reopen'),
      }, 'POST', key)
      dialog.current?.close()
      reload()
    } catch (e) { fail(message(e)) }
    finally { lock(false) }
  }
  const action = payment ? 'Отменить платёж' : 'Отменить операцию'
  return <>
    <button className="reverse-link" type="button" onClick={() => dialog.current?.showModal()}>Отменить</button>
    <dialog ref={dialog} className="reverse-dialog" aria-label={action}>
      <form onSubmit={submit}>
        <h2>{action} на {money(amount)}?</h2>
        <p>Отмена не удаляет {payment ? 'платёж' : 'операцию'} от {date(paidOn)} из журнала. Система добавит обратную запись на всю сумму и пересчитает остатки по счетам.
          {payment && ' Оплаченная сумма по договору уменьшится на сумму платежа.'}</p>
        <label>Дата отмены<DateInput name="date" min={paidOn} defaultValue={paidOn > today() ? paidOn : today()} required /></label>
        <label>Причина<input name="memo" required maxLength={1000} placeholder="Например, ошибочный платёж" /></label>
        {closed && <label className="check"><input name="reopen" type="checkbox" required />Открыть договор повторно и восстановить долг</label>}
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <button type="button" onClick={() => dialog.current?.close()}>Назад</button>
          <button className="danger" disabled={busy}>{action}</button>
        </div>
      </form>
    </dialog>
  </>
}
