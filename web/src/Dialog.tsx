import { X } from 'lucide-react'
import { useWorkspace, type Action, type List } from './model'
import { api, message, field, useData } from './api'
const titles = {
  staff: 'Доступ сотрудника',
  plugin: 'Расширение',
  role: 'Рабочая роль',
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
function StaffForm({ role }: { role: boolean }) {
  const roles = useData<List<{ name: string }>>(role ? null : '/roles')
  const permissions = useData<List<{ key: string; description: string }>>(
    role ? '/permissions' : null,
  )
  if (role)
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
  return (
    <>
      <Input name="full_name" title="ФИО" />
      <Input name="membership_id" title="ID участия в Platform (UUID)" />
      <Input name="position" title="Должность" />
      <Input name="department" title="Отдел" optional />
      {roles.data?.items.map((x) => (
        <label className="check" key={x.name}>
          <input type="checkbox" name="roles" value={x.name} />
          {x.name}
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
          } else {
            url = '/employees'
            body = { ...body, roles: d.getAll('roles') }
          }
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
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <form onSubmit={submit}>
        <div className="line">
          <h2>{a.employee ? 'Изменить доступ' : titles[a.kind]}</h2>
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
            {a.employee.active ? 'Заблокировать' : 'Восстановить'} доступ
            сотрудника {a.employee.full_name}?
          </p>
        ) : (
          (a.kind === 'role' || a.kind === 'staff') && (
            <StaffForm role={a.kind === 'role'} />
          )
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
              Включить расширение для инстанса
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
            <small>Настройки действуют для всего инстанса.</small>
          </>
        )}
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <button type="button" onClick={close} disabled={busy}>
            Отмена
          </button>
          <button className="primary" disabled={busy}>
            {busy ? 'Сохранение…' : 'Сохранить'}
          </button>
        </div>
      </form>
    </dialog>
  )
}
