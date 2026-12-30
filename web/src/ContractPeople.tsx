import { useState, type FormEvent } from 'react'
import { Cake, Home, IdCard, Mail, Phone, Plus } from 'lucide-react'
import { api, date, field, message, useData } from './api'
import { useWorkspace, type List } from './model'
import { Wait } from './Parts'
import type { Doc, Person } from './Clients'
import { formatPhone, editPhone, phonePattern } from './client-input'

function AddContact({ person: p, done }: { person: Person; done: () => void }) {
  const { reload } = useWorkspace()
  const [kind, change] = useState('phone')
  const [error, fail] = useState('')
  const [busy, setBusy] = useState(false)
  const [value, setValue] = useState('')
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const contact = { kind, value: field(new FormData(e.currentTarget), 'contact'), primary: !p.contacts.some(c => c.kind === kind) }
    setBusy(true)
    try {
      await api('/people/' + p.id, {
        last_name: p.last_name, first_name: p.first_name, middle_name: p.middle_name,
        registration_address: p.registration_address, actual_address: p.actual_address,
        birth_date: p.birth_date || '', employee_id: p.employee_id || '', client: p.client,
        archived: p.archived, roles: p.roles, revision: p.revision, contacts: [...p.contacts, contact],
      }, 'PUT')
      reload()
      done()
    } catch (e) {
      fail(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={save}>
      <label>Тип контакта
        <select value={kind} onChange={e => { change(e.target.value); setValue('') }}>
          <option value="phone">Телефон</option><option value="email">Почта</option>
        </select>
      </label>
      <label>{kind === 'phone' ? 'Номер телефона' : 'Электронная почта'}
        <input required name="contact" type={kind === 'phone' ? 'tel' : 'email'}
          pattern={kind === 'phone' ? phonePattern : undefined} value={value}
          onChange={e => setValue(kind === 'phone' ? editPhone(e.currentTarget, value) : e.target.value)} />
      </label>
      {error && <span role="alert">{error}</span>}
      <div className="line"><button type="button" onClick={done}>Отмена</button>
        <button className="primary" disabled={busy}>Сохранить</button></div>
    </form>
  )
}

export function ContractPerson({ id, name, client = false, locked = false }: {
  id: string; name: string; client?: boolean; locked?: boolean
}) {
  const { can, revision } = useWorkspace()
  const [adding, add] = useState(false)
  const path = '/people/' + id
  const { data: p, error } = useData<Person>(can('people.read') ? path : null, revision)
  const docs = useData<List<Doc>>(can('people.read') && can('documents.read') ? path + '/documents' : null, revision)
  if (!can('people.read')) return <section className="card padded"><h2>{name}</h2><small>Нет доступа к личным данным</small></section>
  if (!p) return <Wait error={error} />
  const documents = docs.data?.items.filter(d => !d.archived)
  return (
    <div className="deal-people">
      <section className="card padded">
        <div className="line">
          <h2>{p.full_name}</h2>
          {client && <a href={'#clients/' + p.id}>Карточка клиента</a>}
        </div>
        {p.client === 'blacklisted' && <span className="status blacklisted">В чёрном списке</span>}
        {name !== p.full_name && <small>В договоре — {name}</small>}
        <div className="deal-fact"><Cake /><span><small>Дата рождения</small>{date(p.birth_date)}</span></div>
        <div className="deal-fact"><Home /><span><small>Место проживания</small>{p.actual_address || '—'}</span></div>
        <div className="deal-fact"><Home /><span><small>Адрес регистрации</small>{p.registration_address || '—'}</span></div>
        {docs.error && <span role="alert">{docs.error}</span>}
        {documents?.map(d => (
          <div className="deal-fact" key={d.id}><IdCard /><span><small>{d.kind}</small>{d.series} {d.number}</span></div>
        ))}
        {documents?.length === 0 && <small>Документы не добавлены</small>}
      </section>
      <section className="card padded">
        <h2>Контакты</h2>
        {!p.contacts.length && <small>Контактов пока нет</small>}
        {p.contacts.map(c => (
          <div className="deal-fact" key={c.kind + c.value}>
            {c.kind === 'phone' ? <Phone /> : <Mail />}
            <a href={(c.kind === 'phone' ? 'tel:' : 'mailto:') + c.value}>
              {c.kind === 'phone' && /^\+7\d{10}$/.test(c.value) ? formatPhone(c.value) : c.value}
            </a>
          </div>
        ))}
        {client && !locked && can('people.manage') && (adding
          ? <AddContact person={p} done={() => add(false)} />
          : <button onClick={() => add(true)}><Plus />Добавить контакт</button>)}
      </section>
    </div>
  )
}
