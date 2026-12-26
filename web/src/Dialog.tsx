import { X } from 'lucide-react'
import { useWorkspace, type Action, type List } from './model'
import { api, message, field, useData } from './api'
const titles = {
  staff: 'Доступ сотрудника',
  plugin: 'Расширение',
  role: 'Новая роль',
}
import { useEffect, useRef, useState, type FormEvent } from 'react'
function Input({
  name,
  title,
  optional = false,
  type = 'text',
  value = '',
}: {
  name: string
  title: string
  type?: string
  optional?: boolean
  value?: string
}) {
  return (
    <label>
      {title}
      <input
        type={type}
        name={name}
        defaultValue={value}
        required={!optional}
      />
    </label>
  )
}
function RoleForm() {
  const permissions =
    useData<List<{ key: string; description: string }>>('/rules')
  return (
    <>
      <Input name="name" title="Название роли" />
      {permissions.data?.items
        .filter(
          (x) => !['extensions.manage', 'employees.manage'].includes(x.key),
        )
        .map((x) => (
          <label key={x.key} className="check">
            <input type="checkbox" name="permissions" value={x.key} />
            {x.description}
          </label>
        ))}
    </>
  )
}
export function Dialog({
  action: a,
  close,
}: {
  action: Action
  close: () => void
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const { reload, refreshPlugins } = useWorkspace()
  const [busy, wait] = useState(false),
    [error, fail] = useState('')
  const retry = useRef({ data: '', key: '' })
  useEffect(() => {
    const el = ref.current!
    el.showModal()
    return () => el.close()
  }, [])
  const p = a.plugin?.plugin
  const accessAction = a.employee?.active ? 'Заблокировать' : 'Восстановить'
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    wait(true)
    fail('')
    const d = new FormData(e.currentTarget),
      get = (name: string) => field(d, name)
    let url = '',
      body: object = Object.fromEntries(d),
      method = 'POST'
    try {
      switch (a.kind) {
        case 'role':
          url = '/roles'
          body = { name: get('name'), permissions: d.getAll('permissions') }
          break
        case 'staff':
          if (a.employee) {
            url = '/employees/' + a.employee.membership_id + '/status'
            method = 'PATCH'
            body = { active: !a.employee.active }
          } else throw Error('Выберите сотрудника')
          break
        case 'plugin':
          url = '/workspace/plugins/' + p!.id
          method = 'PUT'
          body = {
            sha256: p!.sha256,
            enabled: d.has('enabled'),
            settings: Object.fromEntries(
              Object.keys(p!.settings).map((k) => [k, get('setting.' + k)]),
            ),
          }
          break
      }
      const fingerprint = JSON.stringify([url, body])
      if (retry.current.data !== fingerprint)
        retry.current = { data: fingerprint, key: crypto.randomUUID() }
      await api<{ id: string }>(url, body, method, retry.current.key)
      if (a.kind === 'plugin') refreshPlugins()
      else reload()
      close()
    } catch (err) {
      fail(message(err))
      wait(false)
    }
  }
  return (
    <dialog
      aria-labelledby="dialog-title"
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <form onSubmit={submit}>
        <div className="line">
          <h2 id="dialog-title">
            {a.employee ? 'Изменить доступ' : titles[a.kind]}
          </h2>
          <button
            type="button"
            onClick={close}
            disabled={busy}
            aria-label="Закрыть"
          >
            <X />
          </button>
        </div>
        {a.employee ? (
          <p>
            {accessAction} доступ сотрудника {a.employee.full_name}?
          </p>
        ) : (
          a.kind === 'role' && <RoleForm />
        )}
        {p && (
          <>
            <strong>{p.ui.title}</strong>
            <label className="check">
              <input
                type="checkbox"
                name="enabled"
                defaultChecked={p.enabled}
              />
              Включить расширение
            </label>
            {Object.entries(p.ui.settings || {}).map(([k, v]) => (
              <Input
                optional
                name={'setting.' + k}
                key={k}
                title={v}
                value={p.settings[k]}
              />
            ))}
            <small>Настройки действуют для всех сотрудников.</small>
          </>
        )}
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <button type="button" onClick={close} disabled={busy}>
            Отмена
          </button>
          <button
            className={a.employee?.active ? 'danger' : 'primary'}
            disabled={busy}
          >
            {busy ? 'Сохранение…' : a.employee ? accessAction : 'Сохранить'}
          </button>
        </div>
      </form>
    </dialog>
  )
}
