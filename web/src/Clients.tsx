import { DateInput } from './DateInput'
import { useState, type FormEvent } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  Pencil,
  ChevronDown,
  ListFilter,
  Plus,
  Download,
  X,
  Search,
  ChevronRight,
  Phone,
  UsersRound,
  SearchX,
} from 'lucide-react'
import { api, date, field, message, useData } from './api'
import { useColumns, useWorkspace, type List } from './model'
import './client-list.css'
import { useDraft, useDraftForm } from './drafts'
import {
  editName,
  editPhone,
  formatPhone,
  namePattern,
  phonePattern,
  today,
} from './client-input'
import { extraFields } from './extra-fields'
import { Wait, Title, Page } from './Parts'

type Contact = { kind: 'phone' | 'email'; value: string; primary: boolean }
export type Person = {
  extra?: Record<string, string>
  client_id: string | null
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
export type Doc = {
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
function clientLabels(p: Person) {
  return [
    p.roles.includes('investor') && 'Инвестор',
    p.employee_id && 'Сотрудник',
  ].filter(Boolean)
}
function Tags({ p }: { p: Person }) {
  const names = [
    ...clientLabels(p),
    p.archived && 'Карточка в архиве',
  ]
  return (
    <div className="tags">
      <ClientStatus person={p} />
      {names.map(
        (n) =>
          n && (
            <span className="tag" key={n}>
              {n}
            </span>
          ),
      )}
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
      <div className="directory" key={id}>
        <a className="back" href="#clients">
          <ArrowLeft />
          Клиенты
        </a>
        {id === 'new' && can('people.manage') ? (
          <ClientEditor />
        ) : id === 'new' ? (
          <Wait error="Нет прав для добавления клиента" />
        ) : person.data?.client ? (
          <Profile p={person.data} />
        ) : (
          <Wait error={person.data ? 'Клиент не найден' : person.error} />
        )}
      </div>
    )
  function changePage(next: number) {
    page(next)
    window.scrollTo(0, 0)
  }
  const filtered = Boolean(q || status)
  function reset() {
    search('')
    filter('')
    page(0)
  }
  return (
    <section className="client-list">
      <Title actions={<NewClient />}>Клиенты</Title>
      <div className="card cl-panel">
        <div className="cl-tools">
          <label className="search">
            <Search />
            <input
              type="search"
              aria-label="Поиск клиентов"
              placeholder="ФИО, телефон или почта"
              value={q}
              onChange={(e) => {
                search(e.target.value)
                page(0)
              }}
            />
          </label>
          <label className="filter">
            <ListFilter />
            <select
              aria-label="Статус клиента"
              value={status}
              onChange={(e) => {
                filter(e.target.value)
                page(0)
              }}
            >
              <option value="">Все, кроме архива</option>
              {Object.entries(states).map(([v, n]) => (
                <option key={v} value={v}>
                  {v === 'active' ? 'Активные' : v === 'archived' ? 'Архив' : n}
                </option>
              ))}
            </select>
            <ChevronDown />
          </label>
        </div>
        {!list.data ? (
          <Wait error={list.error} />
        ) : list.data.items.length ? (
          <>
            <ClientTable people={list.data.items} />
            <div className="cl-footer">
              <span aria-live="polite">
                {list.data.total > 30
                  ? offset +
                    1 +
                    '–' +
                    Math.min(offset + 30, list.data.total) +
                    ' из ' +
                    list.data.total
                  : (filtered ? 'Найдено' : 'Всего') + ' · ' + list.data.total}
              </span>
              {list.data.total > 30 && (
                <div className="actions">
                  <button
                    disabled={!offset}
                    onClick={() => changePage(offset - 30)}
                  >
                    Назад
                  </button>
                  <button
                    disabled={offset + 30 >= list.data.total}
                    onClick={() => changePage(offset + 30)}
                  >
                    Далее
                  </button>
                </div>
              )}
            </div>
          </>
        ) : offset ? (
          <div className="empty">
            <p>На этой странице больше нет записей</p>
            <button onClick={() => changePage(0)}>На первую страницу</button>
          </div>
        ) : (
          <ClientEmpty reset={filtered ? reset : undefined} />
        )}
      </div>
    </section>
  )
}

function NewClient() {
  const { can } = useWorkspace()
  return can('people.manage') ? (
    <a className="primary" href="#clients/new">
      <Plus />
      Новый клиент
    </a>
  ) : null
}

function ClientStatus({ person }: { person: Person }) {
  const state = person.archived ? 'archived' : person.client || 'active'
  return <span className={'status ' + state}>{states[state]}</span>
}

function ClientEmpty({ reset }: { reset?: () => void }) {
  const { can } = useWorkspace()
  return (
    <div className="empty" role="status">
      {reset ? <SearchX /> : <UsersRound />}
      <h2>{reset ? 'Клиенты не найдены' : 'Клиентов пока нет'}</h2>
      {reset ? (
        <button onClick={reset}>Сбросить поиск и фильтр</button>
      ) : (
        can('people.manage') && (
          <p>Нажмите «Новый клиент», чтобы добавить первую запись.</p>
        )
      )}
    </div>
  )
}

export function RecentClients() {
  const { revision } = useWorkspace()
  const { data, error } = useData<List<Person>>('/clients?limit=5', revision)
  return (
    <section className="client-list card recent">
      <div className="line">
        <h2>Недавние клиенты</h2>
        <NewClient />
      </div>
      {!data ? (
        <Wait error={error} />
      ) : data.items.length ? (
        <>
          <ClientTable people={data.items} />
          <a className="all-clients" href="#clients">
            Все клиенты <ArrowRight />
          </a>
        </>
      ) : (
        <ClientEmpty />
      )}
    </section>
  )
}

function ClientTable({ people }: { people: Person[] }) {
  const columns = useColumns('clients')
  return (
    <table aria-label="Список клиентов">
      <thead>
        <tr>
          <th>Клиент</th>
          <th>Контакты</th>
          <th>Дата рождения</th>
          <th>Статус</th>
          {columns.map(l => <th key={l.route}>{l.column?.label}</th>)}
          <th aria-label="Открыть" />
        </tr>
      </thead>
      <tbody>
        {people.map((p) => {
          const primary = (kind: string) =>
            p.contacts.find((c) => c.kind === kind && c.primary)?.value
          const phone = primary('phone'),
            email = primary('email')
          const secondary = clientLabels(p).join(' · ')
          return (
            <tr
              key={p.id}
              onClick={(event) => {
                if (
                  (event.target as Element).closest('a,button,input,select,textarea,[role=button]') ||
                  window.getSelection()?.toString()
                )
                  return
                location.hash = 'clients/' + p.id
              }}
            >
              <td>
                <a className="cl-name" href={'#clients/' + p.id}>
                  {p.full_name}
                </a>
                {secondary && <small>{secondary}</small>}
              </td>
              <td>
                {phone ? (
                  <a className="cl-phone" href={'tel:' + phone}>
                    <Phone />
                    {phone.replace(
                      /^\+7(\d{3})(\d{3})(\d{2})(\d{2})$/,
                      '+7 $1 $2-$3-$4',
                    )}
                  </a>
                ) : (
                  !email && <span className="cl-muted">Нет контактов</span>
                )}
                {email && (
                  <a className="cl-mail" href={'mailto:' + email}>
                    {email}
                  </a>
                )}
              </td>
              <td>
                <span className="cl-mobile">Дата рождения · </span>
                {date(p.birth_date)}
              </td>
              <td>
                <ClientStatus person={p} />
              </td>
              {columns.map(l => (
                <td key={l.route} className="extension-cell">
                  <span className="cl-mobile">{l.column?.label} · </span>
                  <Page route={l.route} data={p} />
                </td>
              ))}
              <td>
                <ChevronRight />
              </td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

function Profile({ p }: { p: Person }) {
  const { can } = useWorkspace()
  const [edit, set] = useState(false)
  if (edit) return <ClientEditor p={p} cancel={() => set(false)} />
  return (
    <Page route="client" data={p}>
      <Title
        actions={<Page route="client.actions" data={p}>{
          can('people.manage') && (
            <button className="primary" onClick={() => set(true)}>
              <Pencil /> Изменить
            </button>
          )
        }</Page>}
      >
        {p.full_name}
      </Title>
      {can('sales.read') && p.client_id && (
        <div className="actions sale-links">
          <a href={'#sales/list?client=' + p.client_id}>Рассрочки клиента</a>
          {can('sales.create') && p.client === 'active' && !p.archived && (
            <a href={'#sales/new?person=' + p.id}>Оформить рассрочку</a>
          )}
        </div>
      )}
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
    </Page>
  )
}
const nextNameField = {
  last_name: 'first_name',
  first_name: 'middle_name',
  middle_name: 'birth_date',
}

function NameInput({ name, value }: { name: keyof typeof nextNameField; value?: string }) {
  return (
    <input
      name={name}
      defaultValue={value}
      required={name !== 'middle_name'}
      autoCapitalize="words"
      pattern={namePattern}
      title="Пробел — следующее поле. Shift + пробел — пробел внутри ФИО."
      onKeyDown={(event) => {
        if (event.key !== ' ' || event.shiftKey || event.altKey || event.ctrlKey ||
            event.metaKey || event.nativeEvent.isComposing) return
        const input = event.currentTarget
        if (input.selectionStart !== input.value.length || !input.value.trim()) return
        const next = input.form?.elements.namedItem(nextNameField[name])
        if (next instanceof HTMLInputElement) {
          event.preventDefault()
          if (!event.repeat) next.focus()
        }
      }}
      onChange={(event) => editName(event.currentTarget)}
      onBlur={(event) => {
        event.currentTarget.value = event.currentTarget.value.trim()
      }}
    />
  )
}

type EditorProps = {
  p?: Person
  cancel?: () => void
  onCreated?: (id: string) => void
  notifyRestore?: boolean
}

export function ClientEditor(props: EditorProps) {
  const [version, reset] = useState(0)
  return <ClientForm key={version} {...props} reset={() => reset(version + 1)} />
}

function ClientForm({ p, cancel, onCreated, notifyRestore, reset }: EditorProps & { reset: () => void }) {
  const storage = useDraft<Contact[]>(p ? null : 'client', value =>
    Array.isArray(value) && value.every(c =>
      (c.kind === 'phone' || c.kind === 'email') &&
      typeof c.value === 'string' && typeof c.primary === 'boolean'),
  )
  const { reload } = useWorkspace()
  const [contacts, set] = useState<Contact[]>(() =>
    storage.initial.data?.extra ?? (p?.contacts || []).map((c) =>
      c.kind === 'phone' && /^\+7\d{10}$/.test(c.value)
        ? { ...c, value: formatPhone(c.value) }
        : c,
    ),
  )
  const [error, fail] = useState(''),
    [busy, wait] = useState(false)
  const draft = useDraftForm(storage, contacts, reset, busy, notifyRestore)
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
          ...Object.fromEntries([...d].filter(([key]) => !key.startsWith('wp:'))),
          extra: extraFields(d),
          client: p ? field(d, 'client') : 'active',
          roles: p?.roles ?? [],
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
      draft.clear()
      if (onCreated) return onCreated(result.id)
      cancel?.()
      location.hash = 'clients/' + result.id
    } catch (err) {
      fail(message(err))
    } finally {
      wait(false)
    }
  }
  return (
    <form {...draft.formProps} onSubmit={save}>
      {p ? (
        <h1>Изменить карточку клиента</h1>
      ) : (
        <Title actions={draft.notice}>Новый клиент</Title>
      )}
      <section className="card padded">
        <div className="line">
          <h2>Личные данные</h2>
        </div>
        <div className="fields">
          <Page route="client.field.last_name" data={p}>
            <label>
              Фамилия *
              <NameInput name="last_name" value={p?.last_name} />
            </label>
          </Page>
          <Page route="client.field.first_name" data={p}>
            <label>
              Имя *
              <NameInput name="first_name" value={p?.first_name} />
            </label>
          </Page>
          <Page route="client.field.middle_name" data={p}>
            <label>
              Отчество
              <NameInput name="middle_name" value={p?.middle_name} />
            </label>
          </Page>
          <Page route="client.field.birth_date" data={p}>
            <label>
              Дата рождения
              <DateInput
                max={today()}
                name="birth_date"
                defaultValue={p?.birth_date || ''}
              />
            </label>
          </Page>
          <Page route="client.field.registration_address" data={p}>
            <label>
              Адрес регистрации
              <input
                name="registration_address"
                defaultValue={p?.registration_address}
              />
            </label>
          </Page>
          <Page route="client.field.actual_address" data={p}>
            <label>
              Место проживания
              <input name="actual_address" defaultValue={p?.actual_address} />
            </label>
          </Page>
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
              aria-label={c.kind === 'phone' ? 'Телефон' : 'Электронная почта'}
              type={c.kind === 'phone' ? 'tel' : 'email'}
              placeholder={
                c.kind === 'phone' ? '+7 (999) 999-99-99' : 'name@example.ru'
              }
              pattern={c.kind === 'phone' ? phonePattern : undefined}
              title={
                c.kind === 'phone'
                  ? 'Введите полный номер, например +7 (999) 999-99-99'
                  : undefined
              }
              value={c.value}
              onChange={(e) => {
                const value =
                  c.kind === 'phone'
                    ? editPhone(e.currentTarget, c.value)
                    : e.currentTarget.value
                set(contacts.map((a, j) => (i === j ? { ...a, value } : a)))
              }}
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
      <Page route="client.fields" data={p} />
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <button
          type="button"
          onClick={() => (cancel ? cancel() : (location.hash = 'clients'))}
        >
          Отмена
        </button>
        <button className="primary" disabled={busy}>
          {busy ? 'Сохранение…' : 'Сохранить'}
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
              Вид документа *
              <input name="kind" defaultValue="Паспорт" required />
            </label>
            <label>
              Серия
              <input name="series" />
            </label>
            <label>
              Номер *
              <input name="number" required />
            </label>
            <label>
              Дата выдачи
              <DateInput max={today()} name="issued_on" />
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
