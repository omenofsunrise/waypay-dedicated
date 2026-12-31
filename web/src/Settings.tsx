import { tr } from './terms'
import { useState, type FormEvent } from 'react'
import { Hash } from 'lucide-react'
import { api, message, useData } from './api'
import { Ui, Title, Wait } from './Parts'

export const numberingPath = '/sales/settings/numbering'
export type Numbering = { current: number; minimum: number }

export function Settings() {
  const [revision, refresh] = useState(0)
  const { data, error } = useData<Numbering>(numberingPath, revision)
  const [busy, setBusy] = useState(false)
  const [issue, fail] = useState('')
  const [saved, setSaved] = useState<Numbering>()
  const [input, edit] = useState<string>()
  const state = saved ?? data
  const value = input ?? String(state?.current ?? '')
  const number = Number(value)
  const valid = !!value && number >= (state?.minimum ?? 0) && Number.isSafeInteger(number + 1)

  async function save(event: FormEvent) {
    event.preventDefault()
    if (!state || !valid || busy || number === state.current) return
    setBusy(true)
    fail('')
    try {
      setSaved(await api<Numbering>(numberingPath, {
        expected: state.current, current: number,
      }, 'PUT'))
      edit(undefined)
    } catch (e) {
      fail(message(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Title>{tr('settings.title')}</Title>
      <section className="card padded contract-settings">
        <h2><Hash /> {tr('settings.numbering')}</h2>
        {!state ? <Wait error={error} /> : (
          <form onSubmit={save}>
            <label>
              {tr('settings.current')}
              <Ui id="settings.number">
                <input inputMode="numeric" required value={value} disabled={busy}
                  onChange={e => {
                    if (!/^\d*$/.test(e.target.value)) return
                    edit(e.target.value)
                    fail('')
                  }} />
              </Ui>
            </label>
            <div className="next-number">
              {tr('settings.next')} <b>{valid ? '№' + (number + 1) : '—'}</b>
            </div>
            <small>{tr('settings.help')} {state.minimum}.</small>
            {!valid && <span role="alert">{tr('settings.range', { minimum: state.minimum })}</span>}
            {issue && <span role="alert">{issue}</span>}
            {saved && input === undefined && <span role="status">{tr('settings.saved')}</span>}
            <div className="actions">
              <Ui id="settings.refresh">
                <button type="button" disabled={busy} onClick={() => {
                  setSaved(undefined)
                  edit(undefined)
                  fail('')
                  refresh(n => n + 1)
                }}>{tr('settings.refresh')}</button>
              </Ui>
              <Ui id="settings.save">
                <button className="primary" disabled={!valid || busy || number === state.current}>
                  {busy ? tr('settings.saving') : tr('settings.save')}
                </button>
              </Ui>
            </div>
          </form>
        )}
      </section>
    </>
  )
}
