import { useContextMenu } from './useContextMenu'
import { ru } from './ru'
import { tr } from './terms'
import { Comments } from './Comments'
import type { Summary } from './Contracts'
import { useSavedSearch } from './useSavedSearch'
import { usePagedApi, type ListPage } from './InfiniteList'
import { NameInput } from './NameInput'
import { DateInput } from './DateInput'
import { useState, type FormEvent } from 'react'
import {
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
import { Ui, Wait, Title, Page } from './Parts'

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
  get active() { return tr('client.active') },
  get blacklisted() { return tr('client.blacklisted') },
  get archived() { return tr('client.archived') },
}
function clientLabels(p: Person) {
  return [
    p.roles.includes('investor') && tr('client.investor'),
    p.employee_id && tr('client.employee'),
  ].filter(Boolean)
}
function Tags({ p }: { p: Person }) {
  const names = [
    ...clientLabels(p),
    p.archived && tr('client.card_archived'),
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
        <Ui id="client.back">
          <a className="back" href="#clients">
            <ArrowLeft />
            {tr('client.back')}
          </a>
        </Ui>
        {id === 'new' && can('people.manage') ? (
          <ClientEditor />
        ) : id === 'new' ? (
          <Wait error={tr('client.error.create')} />
        ) : person.data?.client ? (
          <Profile p={person.data} />
        ) : (
          <Wait error={person.data ? tr('client.error.missing') : person.error} />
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
      <Title actions={<NewClient />}>{tr('client.back')}</Title>
      <div className="card cl-panel">
        <div className="cl-tools">
          <label className="search">
            <Search />
            <Ui id="clients.search">
              <input
                type="search"
                aria-label={tr('clients.search')}
                placeholder={tr('clients.hint')}
                value={q}
                onChange={(e) => {
                  search(e.target.value)
                }}
              />
            </Ui>
          </label>
          <label className="filter">
            <ListFilter />
            <Ui id="clients.status">
              <select
                aria-label={tr('clients.status')}
                value={status}
                onChange={(e) => {
                  filter(e.target.value)
                }}
              >
                <option value="">{tr('clients.all')}</option>
                <option value="blacklisted">{states.blacklisted}</option>
                <option value="archived">{tr('clients.archived')}</option>
              </select>
            </Ui>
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
    <Ui id="clients.create">
      <a className="primary" href="#clients/new">
        <Plus />
        {tr('clients.create')}
      </a>
    </Ui>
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
      <h2>{reset ? tr('clients.not_found') : tr('clients.empty')}</h2>
      {reset ? (
        <Ui id="clients.reset"><button onClick={reset}>{tr('clients.reset')}</button></Ui>
      ) : (
        can('people.manage') && (
          <p>{tr('clients.help')}</p>
        )
      )}
    </div>
  )
}

export function RecentClients() {
  const { revision } = useWorkspace()
  const { data, error } = useData<List<Person>>('/clients?limit=5', revision)
  return (
    <Ui id="overview.recent_clients" data={data}>
      <section className="client-list card recent">
        <div className="line">
          <h2>{tr('overview.recent_clients')}</h2>
        </div>
        {!data ? (
          <Wait error={error} />
        ) : data.items.length ? (
          <>
            <ClientTable people={data.items} />
            <Ui id="overview.all_clients">
              <a className="all-clients" href="#clients">
                {tr('overview.all_clients')} <ArrowRight />
              </a>
            </Ui>
          </>
        ) : (
          <ClientEmpty />
        )}
      </section>
    </Ui>
  )
}

function ClientTable({ people }: { people: Person[] }) {
  const menu = useContextMenu('client')
  const columns = useColumns('clients')
  return (
    <><Ui id="clients.table" data={people}><table aria-label={tr('clients.table')}>
      <thead>
        <tr>
          <th>{tr('clients.name')}</th>
          <th>{tr('client.contacts')}</th>
          <th>{tr('client.birth_date')}</th>
          <th>{tr('client.status')}</th>
          {columns.map(l => <th key={l.route}>{l.column?.label}</th>)}
          <th aria-label={tr('client.open')} />
        </tr>
      </thead>
      <tbody>
        {people.map((p) => {
          const actions = menu(p, p.full_name)
          const primary = (kind: string) =>
            p.contacts.find((c) => c.kind === kind && c.primary)?.value
          const phone = primary('phone'),
            email = primary('email')
          const secondary = clientLabels(p).join(' · ')
          return (
            <tr
              key={p.id}
              onContextMenu={actions.context}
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
                  !email && <span className="cl-muted">{tr('client.no_contacts')}</span>
                )}
                {email && (
                  <a className="cl-mail" href={'mailto:' + email}>
                    {email}
                  </a>
                )}
              </td>
              <td>
                <span className="cl-mobile">{tr('client.birth_label')} </span>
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
                {actions.button || <ChevronRight />}
              </td>
            </tr>
          )
        })}
      </tbody>
    </table></Ui></>
  )
}

export function ClientContracts({ id, preview = false }: { id: string; preview?: boolean }) {
  const { revision } = useWorkspace()
  const menu = useContextMenu('contract')
  const { data, more } = usePagedApi<ListPage<Summary>>(
    '/sales?filter=client_history&client=' + encodeURIComponent(id), revision,
  )
  return <Ui id="client.contracts"><section className="card padded client-contracts">
    <div className="line">
      <h2><FilePenLine />{tr('client.contracts')} {data && <small>{data.total}</small>}</h2>
      {!preview && <Ui id="client.all_contracts"><a href={'#sales/list?client=' + id}>{tr('client.all_contracts')}</a></Ui>}
    </div>
    {data?.total === 0 && <small>{tr('client.no_contracts')}</small>}
    {data?.items.map(s => {
      const status = s.terminated_at ? tr('contract.terminated') : !s.balance ? tr('contract.closed') : s.overdue ? tr('contract.overdue') : tr('client.active')
      const tone = s.terminated_at || !s.balance ? 'ended' : s.overdue ? 'late' : ''
      const actions = menu(s, '№' + s.number + ' · ' + s.customer)
      const link = <a className="client-contract" key={s.id}
        href={preview ? undefined : '#sales/' + s.id + (s.terminated_at ? '?filter=terminated' : '')}>
        <div className="line">
          <b>№{s.number} {tr('client.signed')} {date(s.signed)}</b>
          <span className={'contract-status ' + tone}>{status}</span>
          {!preview && <ChevronRight />}
        </div>
        <span>{s.goods}</span>
        <small>{tr('client.total')} {money(s.total)}{!s.terminated_at && (" " + tr('client.balance') + " ") + money(s.balance)}</small>
        {preview && !s.terminated_at && s.overdue > 0 && <strong className="sale-late">{tr('client.overdue_amount')} {money(s.overdue)}</strong>}
      </a>
      return actions.button ? <div key={s.id} className="contract-with-menu" onContextMenu={actions.context}>
        {link}{actions.button}
      </div> : link
    })}
    {more}
  </section></Ui>
}

function Profile({ p }: { p: Person }) {
  const menu = useContextMenu('client')
  const actions = menu(p, p.full_name, true)
  const { can } = useWorkspace()
  const [edit, set] = useState(false)
  if (edit) return <ClientEditor p={p} cancel={() => set(false)} />
  return (
    <Page route="client" data={p}>
      <Title
        actions={<Page route="client.actions" data={p}>{
          can('people.manage') && (
            <Ui id="client.edit" data={p}>
              <button className="primary" onClick={() => set(true)}>
                <Pencil /> {tr('client.edit')}
              </button>
            </Ui>
          )
        }{actions.button}</Page>}
      >
        {p.full_name}
      </Title>
      {can('sales.read') && p.client_id && (
        <div className="actions sale-links">
          {can('sales.create') && p.client !== 'archived' && !p.archived && (
            <Ui id="client.new_contract" data={p}><a href={'#sales/new?person=' + p.id}>{tr('client.new_contract')}</a></Ui>
          )}
        </div>
      )}
      <section className="card padded" onContextMenu={actions.context}>
        <Tags p={p} />
        <div className="fields">
          <div>
            <small>{tr('client.birth_date')}</small>
            {date(p.birth_date)}
          </div>
          <div>
            <small>{tr('client.field.registration_address')}</small>
            {p.registration_address || '—'}
          </div>
          <div>
            <small>{tr('client.field.actual_address')}</small>
            {p.actual_address || '—'}
          </div>
          {p.contacts.map((c) => (
            <div key={c.kind + c.value}>
              <small>
                {c.kind === 'phone' ? tr('client.phone') : tr('client.email')}
                {c.primary ? (" " + tr('client.primary')) : ''}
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
        <h1>{tr('client.edit_title')}</h1>
      ) : (
        <Title actions={draft.notice}>{kind === 'guarantor' ? tr('guarantor.create') : tr('clients.create')}</Title>
      )}
      <section className="card padded">
        <div className="line">
          <h2>{tr('client.personal')}</h2>
        </div>
        <div className="fields">
          <Page route="client.field.last_name" data={p}>
            <label>
              {tr('client.field.last_name')}
              <NameInput name="last_name" value={p?.last_name} />
            </label>
          </Page>
          <Page route="client.field.first_name" data={p}>
            <label>
              {tr('client.field.first_name')}
              <NameInput name="first_name" value={p?.first_name} />
            </label>
          </Page>
          <Page route="client.field.middle_name" data={p}>
            <label>
              {tr('client.field.middle_name')}
              <NameInput name="middle_name" after="birth_date" value={p?.middle_name} />
            </label>
          </Page>
          <Page route="client.field.birth_date" data={p}>
            <label>
              {tr('client.birth_date')}
              <DateInput
                max={today()}
                name="birth_date"
                defaultValue={p?.birth_date || ''}
              />
            </label>
          </Page>
          <Page route="client.field.registration_address" data={p}>
            <label>
              {tr('client.field.registration_address')}
              <input
                name="registration_address"
                defaultValue={p?.registration_address}
              />
            </label>
          </Page>
          <Page route="client.field.actual_address" data={p}>
            <label>
              {tr('client.field.actual_address')}
              <input name="actual_address" defaultValue={p?.actual_address} />
            </label>
          </Page>
        </div>
      </section>
      <section className="card padded">
        <div className="line">
          <h2>{tr('client.contacts')}</h2>
          <div className="actions">
            {(['phone', 'email'] as const).map((kind) => (
              <Ui key={kind} id="client.contact.add" data={kind}>
                <button
                  type="button"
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
                  {kind === 'phone' ? tr('client.phone') : tr('client.mail')}
                </button>
              </Ui>
            ))}
          </div>
        </div>
        {contacts.map((c, i) => (
          <div className="contact" key={i}>
            <Ui id="client.contact.value">
              <input
                required
                aria-label={c.kind === 'phone' ? tr('client.phone') : tr('client.email')}
                type={c.kind === 'phone' ? 'tel' : 'email'}
                placeholder={
                  c.kind === 'phone' ? '+7 (999) 999-99-99' : 'name@example.ru'
                }
                pattern={c.kind === 'phone' ? phonePattern : undefined}
                title={
                  c.kind === 'phone'
                    ? tr('client.phone_invalid')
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
            </Ui>
            <label className="check">
              <Ui id="client.contact.primary">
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
              </Ui>
              {tr('client.main')}
            </label>
            <Ui id="client.contact.remove">
              <button
                aria-label={tr('client.contact.remove')}
                type="button"
                onClick={() => remove(i)}
              >
                <X />
              </button>
            </Ui>
          </div>
        ))}
      </section>
      <Page route="client.fields" data={p} />
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <Ui id="client.cancel">
          <button
            type="button"
            onClick={() => (cancel ? cancel() : (location.hash = 'clients'))}
          >
            {tr('client.cancel')}
          </button>
        </Ui>
        <Ui id="client.save">
          <button className="primary" disabled={busy}>
            {busy ? tr('client.saving') : tr('client.save')}
          </button>
        </Ui>
      </div>
    </form>
  )
}
function Documents({ id }: { id: string }) {
  const { can, revision, reload } = useWorkspace()
  const menu = useContextMenu('document')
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
        <h2>{tr('document.title')}</h2>
        {can('documents.manage') && (
          <Ui id="document.add">
            <button disabled={busy} onClick={() => show(!adding)}>
              {adding ? tr('client.cancel') : tr('document.add')}
            </button>
          </Ui>
        )}
      </div>
      {adding && (
        <form onSubmit={upload}>
          <div className="fields">
            <label>
              {tr('document.kind')}
              <Ui id="document.kind"><input name="kind" defaultValue={ru['document.passport']} required /></Ui>
            </label>
            <label>
              {tr('document.series')}
              <Ui id="document.series"><input name="series" /></Ui>
            </label>
            <label>
              {tr('document.number')}
              <Ui id="document.number"><input name="number" required /></Ui>
            </label>
            <label>
              {tr('document.issued_on')}
              <Ui id="document.issued_on"><DateInput max={today()} name="issued_on" /></Ui>
            </label>
            <label>
              {tr('document.issuer')}
              <Ui id="document.issuer"><input name="issuer" /></Ui>
            </label>
            <label>
              {tr('document.files')}
              <Ui id="document.files">
                <input
                  type="file"
                  multiple
                  name="files"
                  accept="image/png,image/jpeg,application/pdf"
                />
              </Ui>
            </label>
          </div>
          <Ui id="document.save">
            <button disabled={busy} className="primary">
              {tr('document.save')}
            </button>
          </Ui>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {!docs.data ? (
        <Wait error={docs.error} />
      ) : !adding && !docs.data.items.length ? (
        <small>{tr('document.empty')}</small>
      ) : (
        docs.data.items.map((d) => {
          const actions = menu(d, [d.kind, d.series, d.number].filter(Boolean).join(' '))
          return <div className="doc" key={d.id} onContextMenu={actions.context}>
            <div className="line">
              <b>
                {d.kind} {d.series} {d.number} {d.archived && tr('document.archived')}
              </b>
              {can('documents.manage') && (
                <Ui id="document.archive" data={d}>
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
                    {d.archived ? tr('document.restore') : tr('document.archive')}
                  </button>
                </Ui>
              )}
              {actions.button}
            </div>
            <small>
              {date(d.issued_on)} {d.issuer}
            </small>
            <div className="actions">
              {d.files.map((f) => (
                <Ui key={f.id} id="document.download" data={f}>
                  <button
                    disabled={busy}
                    onClick={() => run(() => download(f))}
                  >
                    <Download />
                    {f.name}
                  </button>
                </Ui>
              ))}
            </div>
          </div>
        })
      )}
    </section>
  )
}
