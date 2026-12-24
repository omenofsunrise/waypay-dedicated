import { useState, type FormEvent } from 'react'
import {
  ArrowLeft,
  Plus,
  Download,
  X,
  Search,
  ChevronRight,
} from 'lucide-react'
import { api, date, field, message, useData } from './api'
import { useWorkspace, type Staff, type List } from './model'
import { Wait, Title, Empty } from './Parts'

type Contact = { kind: 'phone' | 'email'; value: string; primary: boolean }
type Person = {
  id: string
  full_name: string
  first_name: string
  last_name: string
  middle_name: string
  birth_date: string | null
  registration_address: string
  actual_address: string
  client: string | null
  roles: string[]
  employee_id: string | null
  contacts: Contact[]
  archived: boolean
  revision: number
}
type Doc = {
  id: string
  kind: string
  series: string
  number: string
  issued_on: string | null
  issuer: string
  archived: boolean
  files: { id: string; name: string }[]
}
const states: Record<string, string> = {
  active: 'Активный',
  blacklisted: 'В чёрном списке',
  archived: 'В архиве',
}
const roles: Record<string, string> = {
  investor: 'Инвестор',
  guarantor: 'Поручитель',
}
function Tags({ p }: { p: Person }) {
  const names = [
    p.client && 'Клиент · ' + states[p.client],
    ...p.roles.map((r) => roles[r]),
    p.employee_id && 'Сотрудник',
    p.archived && 'Карточка в архиве',
  ]
  return (
    <div className="tags">
      {names.map((n) => n && <span key={n}>{n}</span>)}
    </div>
  )
}
export function Clients({ id }: { id: string }) {
  const { can, revision } = useWorkspace()
  const [q, search] = useState(''),
    [status, filter] = useState(''),
    [offset, page] = useState(0)
  const list = useData<List<Person> & { total: number }>(
    id
      ? null
      : '/clients?' +
          new URLSearchParams({ search: q, status, offset: String(offset) }),
    revision,
  )
  const person = useData<Person>(
    id && id !== 'new' ? '/people/' + encodeURIComponent(id) : null,
    revision,
  )
  if (id)
    return (
      <div className="directory">
        <a className="back" href="#clients">
          <ArrowLeft />
          Клиенты
        </a>
        {id === 'new' && can('people.manage') ? (
          <Editor />
        ) : person.data?.client ? (
          <Profile p={person.data} />
        ) : (
          <Wait error={person.data ? 'Клиент не найден' : person.error} />
        )}
      </div>
    )
  return (
    <div className="directory">
      <Title
        actions={
          can('people.manage') && (
            <a className="add" href="#clients/new">
              <Plus />
              Новый клиент
            </a>
          )
        }
      >
        Клиенты
      </Title>
      <div className="tools">
        <label>
          <Search />
          <input
            type="search"
            placeholder="ФИО, телефон или почта"
            value={q}
            onChange={(e) => {
              search(e.target.value)
              page(0)
            }}
          />
        </label>
        <select
          aria-label="Статус"
          value={status}
          onChange={(e) => {
            filter(e.target.value)
            page(0)
          }}
        >
          <option value="">Все, кроме архива</option>
          {Object.entries(states).map(([v, n]) => (
            <option key={v} value={v}>
              {n}
            </option>
          ))}
        </select>
      </div>
      <div className="card">
        {list.data ? (
          <>
            {list.data.items.map((p) => (
              <a className="personRow" href={'#clients/' + p.id} key={p.id}>
                <div>
                  <b>{p.full_name}</b>
                  <small>{date(p.birth_date)}</small>
                </div>
                <div>
                  {p.contacts
                    .filter((c) => c.primary)
                    .map((c) => (
                      <div key={c.kind}>{c.value}</div>
                    ))}
                </div>
                <Tags p={p} />
                <ChevronRight />
              </a>
            ))}
            {!list.data.items.length && (
              <Empty>
                {q || status ? 'Совпадений нет' : 'Клиентов пока нет'}
              </Empty>
            )}
            {list.data.total > 30 && (
              <div className="line padded">
                <button disabled={!offset} onClick={() => page(offset - 30)}>
                  Назад
                </button>
                {offset + 1}–{Math.min(offset + 30, list.data.total)} из{' '}
                {list.data.total}
                <button
                  disabled={offset + 30 >= list.data.total}
                  onClick={() => page(offset + 30)}
                >
                  Далее
                </button>
              </div>
            )}
          </>
        ) : (
          <Wait error={list.error} />
        )}
      </div>
    </div>
  )
}
function Profile({ p }: { p: Person }) {
  const { can } = useWorkspace()
  const [edit, set] = useState(false)
  if (edit) return <Editor p={p} cancel={() => set(false)} />
  return (
    <>
      <Title
        actions={
          can('people.manage') && (
            <button className="primary" onClick={() => set(true)}>
              Изменить
            </button>
          )
        }
      >
        {p.full_name}
      </Title>
      <section className="card padded">
        <Tags p={p} />
        <div className="fields">
          <div>
            <small>Дата рождения</small>
            {date(p.birth_date)}
          </div>
          <div>
            <small>Адрес регистрации</small>
            {p.registration_address || '—'}
          </div>
          <div>
            <small>Место проживания</small>
            {p.actual_address || '—'}
          </div>
          {p.contacts.map((c) => (
            <div key={c.kind + c.value}>
              <small>
                {c.kind === 'phone' ? 'Телефон' : 'Электронная почта'}
                {c.primary ? ' · основной' : ''}
              </small>
              <a href={(c.kind === 'phone' ? 'tel:' : 'mailto:') + c.value}>
                {c.value}
              </a>
            </div>
          ))}
        </div>
      </section>
      {can('documents.read') && <Documents id={p.id} />}
    </>
  )
}
function Editor({ p, cancel }: { p?: Person; cancel?: () => void }) {
  const { can, reload } = useWorkspace()
  const [contacts, set] = useState<Contact[]>(p?.contacts || [])
  const [error, fail] = useState(''),
    [busy, wait] = useState(false)
  const staff = useData<List<Staff>>(
    can('employees.manage') && can('employees.read') ? '/employees' : null,
  )
  function remove(i: number) {
    const rows = contacts.filter((_, j) => i !== j)
    const first = rows.find((x) => x.kind === contacts[i]?.kind)
    set(
      rows.map((x) =>
        contacts[i]?.primary && x === first ? { ...x, primary: true } : x,
      ),
    )
  }
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const d = new FormData(e.currentTarget)
    wait(true)
    fail('')
    try {
      const result = await api<{ id: string }>(
        p ? '/people/' + p.id : '/people',
        {
          ...Object.fromEntries(d),
          roles: d.getAll('roles'),
          contacts,
          archived: d.has('archived'),
          employee_id: d.has('employee_id')
            ? field(d, 'employee_id')
            : p?.employee_id || '',
          revision: p?.revision || 0,
        },
        p ? 'PUT' : 'POST',
      )
      reload()
      cancel?.()
      location.hash = 'clients/' + result.id
    } catch (err) {
      fail(message(err))
    } finally {
      wait(false)
    }
  }
  return (
    <form onSubmit={save}>
      <h1>{p ? 'Изменить карточку клиента' : 'Новый клиент'}</h1>
      <section className="card padded">
        <h2>Личные данные</h2>
        <div className="fields">
          <label>
            Фамилия
            <input name="last_name" required defaultValue={p?.last_name} />
          </label>
          <label>
            Имя
            <input name="first_name" required defaultValue={p?.first_name} />
          </label>
          <label>
            Отчество
            <input name="middle_name" defaultValue={p?.middle_name} />
          </label>
          <label>
            Дата рождения
            <input
              type="date"
              name="birth_date"
              defaultValue={p?.birth_date || ''}
            />
          </label>
          <label>
            Адрес регистрации
            <input
              name="registration_address"
              defaultValue={p?.registration_address}
            />
          </label>
          <label>
            Место проживания
            <input name="actual_address" defaultValue={p?.actual_address} />
          </label>
        </div>
      </section>
      <section className="card padded">
        <div className="line">
          <h2>Контакты</h2>
          <div className="actions">
            {(['phone', 'email'] as const).map((kind) => (
              <button
                type="button"
                key={kind}
                onClick={() =>
                  set([
                    ...contacts,
                    {
                      kind,
                      value: '',
                      primary: !contacts.some((c) => c.kind === kind),
                    },
                  ])
                }
              >
                <Plus />
                {kind === 'phone' ? 'Телефон' : 'Почта'}
              </button>
            ))}
          </div>
        </div>
        {contacts.map((c, i) => (
          <div className="contact" key={i}>
            <input
              required
              type={c.kind === 'phone' ? 'tel' : 'email'}
              placeholder={
                c.kind === 'phone' ? '+7 900 000 00 00' : 'name@example.ru'
              }
              value={c.value}
              onChange={(e) =>
                set(
                  contacts.map((a, j) =>
                    i === j ? { ...a, value: e.target.value } : a,
                  ),
                )
              }
            />
            <label className="check">
              <input
                type="radio"
                checked={c.primary}
                onChange={() =>
                  set(
                    contacts.map((a, j) =>
                      a.kind === c.kind ? { ...a, primary: i === j } : a,
                    ),
                  )
                }
              />
              Основной
            </label>
            <button
              aria-label="Удалить контакт"
              type="button"
              onClick={() => remove(i)}
            >
              <X />
            </button>
          </div>
        ))}
      </section>
      <section className="card padded">
        <h2>Статус и роли</h2>
        <div className="fields">
          <label>
            Статус клиента
            <select name="client" defaultValue={p?.client || 'active'}>
              {Object.entries(states).map(([k, n]) => (
                <option key={k} value={k}>
                  {n}
                </option>
              ))}
            </select>
          </label>
          {staff.data && (
            <label>
              Профиль сотрудника
              <select name="employee_id" defaultValue={p?.employee_id || ''}>
                <option value="">Не связан</option>
                {staff.data.items.map((x) => (
                  <option key={x.membership_id} value={x.membership_id}>
                    {x.full_name} · {x.position}
                  </option>
                ))}
              </select>
            </label>
          )}
          <div>
            {Object.entries(roles).map(([k, n]) => (
              <label key={k} className="check">
                <input
                  type="checkbox"
                  name="roles"
                  value={k}
                  defaultChecked={p?.roles.includes(k)}
                />
                {n}
              </label>
            ))}
          </div>
        </div>
        {p?.archived && (
          <label className="check">
            <input
              type="checkbox"
              name="archived"
              defaultChecked={p.archived}
            />
            Оставить карточку в архиве
          </label>
        )}
      </section>
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <button
          type="button"
          onClick={() => (cancel ? cancel() : (location.hash = 'clients'))}
        >
          Отмена
        </button>
        <button className="primary" disabled={busy}>
          Сохранить
        </button>
      </div>
    </form>
  )
}
function Documents({ id }: { id: string }) {
  const { can, revision, reload } = useWorkspace()
  const [adding, show] = useState(false),
    [busy, wait] = useState(false),
    [error, fail] = useState('')
  const path = '/people/' + id + '/documents'
  const docs = useData<List<Doc>>(path, revision)
  async function run(fn: () => Promise<void>) {
    wait(true)
    fail('')
    try {
      await fn()
    } catch (err) {
      fail(message(err))
    } finally {
      wait(false)
    }
  }
  function upload(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const d = new FormData(e.currentTarget)
    if (!(d.get('files') as File)?.name) d.delete('files')
    void run(async () => {
      await api(path, d)
      show(false)
      reload()
    })
  }
  async function download(f: { id: string; name: string }) {
    const link = document.createElement('a')
    link.href = URL.createObjectURL(await api<Blob>('/files/' + f.id))
    link.download = f.name
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 30000)
  }
  return (
    <section className="card padded">
      <div className="line">
        <h2>Документы</h2>
        {can('documents.manage') && (
          <button disabled={busy} onClick={() => show(!adding)}>
            {adding ? 'Отмена' : 'Добавить документ'}
          </button>
        )}
      </div>
      {adding && (
        <form onSubmit={upload}>
          <div className="fields">
            <label>
              Вид документа
              <input name="kind" defaultValue="Паспорт" required />
            </label>
            <label>
              Серия
              <input name="series" />
            </label>
            <label>
              Номер
              <input name="number" required />
            </label>
            <label>
              Дата выдачи
              <input type="date" name="issued_on" />
            </label>
            <label>
              Кем выдан
              <input name="issuer" />
            </label>
            <label>
              До 4 файлов по 5 МБ
              <input
                type="file"
                multiple
                name="files"
                accept="image/png,image/jpeg,application/pdf"
              />
            </label>
          </div>
          <button disabled={busy} className="primary">
            Сохранить документ
          </button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {!docs.data ? (
        <Wait error={docs.error} />
      ) : !adding && !docs.data.items.length ? (
        <small>Документов пока нет</small>
      ) : (
        docs.data.items.map((d) => (
          <div className="doc" key={d.id}>
            <div className="line">
              <b>
                {d.kind} {d.series} {d.number} {d.archived && '· В архиве'}
              </b>
              {can('documents.manage') && (
                <button
                  disabled={busy}
                  onClick={() =>
                    run(async () => {
                      await api(
                        '/documents/' + d.id,
                        { archived: !d.archived },
                        'PATCH',
                      )
                      reload()
                    })
                  }
                >
                  {d.archived ? 'Восстановить' : 'В архив'}
                </button>
              )}
            </div>
            <small>
              {date(d.issued_on)} {d.issuer}
            </small>
            <div className="actions">
              {d.files.map((f) => (
                <button
                  disabled={busy}
                  key={f.id}
                  onClick={() => run(() => download(f))}
                >
                  <Download />
                  {f.name}
                </button>
              ))}
            </div>
          </div>
        ))
      )}
    </section>
  )
}
