import { tr } from './terms'
import { Ui } from './Parts'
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
  const openDialog = () => dialog.current?.showModal()
  const action = tr(payment ? 'payment.reverse.confirm' : 'cash.reverse.confirm')
  return <>
    <Ui id={payment ? 'payment.reverse' : 'cash.reverse'} data={{ id, amount, paidOn, closed, payment, openDialog }}>
      <button className="reverse-link" type="button" onClick={openDialog}>{tr(payment ? 'payment.reverse' : 'cash.reverse')}</button>
    </Ui>
    <dialog ref={dialog} className="reverse-dialog" aria-label={action}>
      <form onSubmit={submit}>
        <h2>{tr(payment ? 'payment.reverse.title' : 'cash.reverse.title', { amount: money(amount) })}</h2>
        <p>{tr(payment ? 'payment.reverse.description' : 'cash.reverse.description', { date: date(paidOn) })}</p>
        <label>{tr('reverse.date')}<Ui id="reverse.date"><DateInput name="date" min={paidOn} defaultValue={paidOn > today() ? paidOn : today()} required /></Ui></label>
        <label>{tr('reverse.reason')}<Ui id="reverse.memo"><input name="memo" required maxLength={1000} placeholder={tr('reverse.hint')} /></Ui></label>
        {closed && <label className="check"><Ui id="reverse.reopen"><input name="reopen" type="checkbox" required /></Ui>{tr('reverse.reopen')}</label>}
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <Ui id="reverse.back"><button type="button" onClick={() => dialog.current?.close()}>{tr('reverse.back')}</button></Ui>
          <Ui id="reverse.confirm" data={{ id, amount, paidOn, closed, payment }}><button className="danger" disabled={busy}>{action}</button></Ui>
        </div>
      </form>
    </dialog>
  </>
}
