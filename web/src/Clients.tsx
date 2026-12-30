import { ClientMenu, type Target } from './ClientMenu'
import { Comments } from './Comments'
import type { Summary } from './Contracts'
import { useSavedSearch } from './useSavedSearch'
import { usePagedApi, type ListPage } from './InfiniteList'
import { NameInput } from './NameInput'
import { DateInput } from './DateInput'
import { useState, type MouseEvent, type FormEvent } from 'react'
import {
  Ellipsis,
  ArrowLeft,
  FilePenLine,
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
import { api, date, field, message, money, useData } from './api'
import { useColumns, useWorkspace, type List } from './model'
import './client-list.css'
import { useDraft, useDraftForm } from './drafts'
import {
  editPhone,
  formatPhone,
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
  const [q, search] = useSavedSearch('clients'),
    [status, filter] = useState('')
  const list = usePagedApi<ListPage<Person>>(
    id ? null : '/clients?' + new URLSearchParams({ search: q, status }), revision,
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
  const filtered = Boolean(q || status)
  function reset() {
    search('')
    filter('')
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
              }}
            >
              <option value="">Все, кроме архива</option>
              <option value="blacklisted">{states.blacklisted}</option>
              <option value="archived">Архив</option>
            </select>
            <ChevronDown />
          </label>
        </div>
        {!list.data ? (
          list.more
        ) : list.data.items.length ? (
          <>
            <ClientTable people={list.data.items} />
          </>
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

function useClientMenu(profile = false) {
  const { can } = useWorkspace()
  const [target, set] = useState<Target>()
  const manage = can('people.manage')
  function context(p: Person) {
    if (!manage) return
    return (event: MouseEvent) => {
      event.preventDefault()
      set({ p, x: event.clientX, y: event.clientY })
    }
  }
  function button(p: Person) {
    return manage && <button type="button" className="client-more" aria-haspopup="dialog"
      aria-label={'Действия с клиентом ' + p.full_name} onClick={event => {
        const rect = event.currentTarget.getBoundingClientRect()
        set({ p, x: rect.right - 300, y: rect.bottom + 5 })
      }}><Ellipsis /></button>
  }
  return { context, button, menu: manage && target &&
    <ClientMenu {...target} profile={profile} close={() => set(undefined)} /> }
}

function ClientTable({ people }: { people: Person[] }) {
  const actions = useClientMenu()
  const columns = useColumns('clients')
  return (
    <><table aria-label="Список клиентов">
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
              onContextMenu={actions.context(p)}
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
                {actions.button(p) || <ChevronRight />}
              </td>
            </tr>
          )
        })}
      </tbody>
    </table>{actions.menu}</>
  )
}

export function ClientContracts({ id, preview = false }: { id: string; preview?: boolean }) {
  const { revision } = useWorkspace()
  const { data, more } = usePagedApi<ListPage<Summary>>(
    '/sales?filter=client_history&client=' + encodeURIComponent(id), revision,
  )
  return <section className="card padded client-contracts">
    <div className="line">
      <h2><FilePenLine />Договоры {data && <small>{data.total}</small>}</h2>
      {!preview && <a href={'#sales/list?client=' + id}>К рассрочкам</a>}
    </div>
    {data?.total === 0 && <small>Договоров пока нет</small>}
    {data?.items.map(s => {
      const status = s.terminated_at ? 'Расторгнут' : !s.balance ? 'Закрыт' : s.overdue ? 'Просрочен' : 'Активный'
      const tone = s.terminated_at || !s.balance ? 'ended' : s.overdue ? 'late' : ''
      return <a className="client-contract" key={s.id}
        href={preview ? undefined : '#sales/' + s.id + (s.terminated_at ? '?filter=terminated' : '')}>
        <div className="line">
          <b>№{s.number} от {date(s.signed)}</b>
          <span className={'contract-status ' + tone}>{status}</span>
          {!preview && <ChevronRight />}
        </div>
        <span>{s.goods}</span>
        <small>Сумма {money(s.total)}{!s.terminated_at && ' · Остаток ' + money(s.balance)}</small>
        {preview && !s.terminated_at && s.overdue > 0 && <strong className="sale-late">Просрочено {money(s.overdue)}</strong>}
      </a>
    })}
    {more}
  </section>
}

function Profile({ p }: { p: Person }) {
  const actions = useClientMenu(true)
  const { can } = useWorkspace()
  const [edit, set] = useState(false)
  if (edit) return <ClientEditor p={p} cancel={() => set(false)} />
  return (
    <Page route="client" data={p}>
      {actions.menu}
      <Title
        actions={<Page route="client.actions" data={p}>{
          can('people.manage') && (
            <button className="primary" onClick={() => set(true)}>
              <Pencil /> Изменить
            </button>
          )
        }{actions.button(p)}</Page>}
      >
        {p.full_name}
      </Title>
      {can('sales.read') && p.client_id && (
        <div className="actions sale-links">
          {can('sales.create') && p.client !== 'archived' && !p.archived && (
            <a href={'#sales/new?person=' + p.id}>Оформить рассрочку</a>
          )}
        </div>
      )}
      <section className="card padded" onContextMenu={actions.context(p)}>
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
      {p.client_id && <div className="client-activity">
        {can('sales.read') && <ClientContracts id={p.client_id} />}
        <Comments subject="clients" id={p.client_id} />
      </div>}
      {can('documents.read') && <Documents id={p.id} />}
    </Page>
  )
}
type EditorProps = {
  p?: Person
  cancel?: () => void
  kind?: 'client' | 'guarantor'
  onCreated?: (id: string, fullName: string) => void
  notifyRestore?: boolean
}

export function ClientEditor(props: EditorProps) {
  const [version, reset] = useState(0)
  return <ClientForm key={version} {...props} reset={() => reset(version + 1)} />
}

function ClientForm({ p, cancel, onCreated, kind = 'client', notifyRestore, reset }: EditorProps & { reset: () => void }) {
  const storage = useDraft<Contact[]>(p ? null : kind, value =>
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
          roles: p?.roles ?? (kind === 'guarantor' ? ['guarantor'] : []),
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
      if (onCreated) {
        const name = ['last_name', 'first_name', 'middle_name'].map(key => field(d, key)).filter(Boolean)
        return onCreated(result.id, name.join(' '))
      }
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
        <Title actions={draft.notice}>{kind === 'guarantor' ? 'Новый поручитель' : 'Новый клиент'}</Title>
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
              <NameInput name="middle_name" after="birth_date" value={p?.middle_name} />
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
