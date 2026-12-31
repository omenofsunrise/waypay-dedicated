import { kindLabel } from './documentTypes'
import { tr } from './terms'
import { useState, type FormEvent } from 'react'
import { Cake, Home, IdCard, Mail, Phone, Plus } from 'lucide-react'
import { api, date, field, message, useData } from './api'
import { useWorkspace, type List } from './model'
import { Ui, Wait } from './Parts'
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
      <label>{tr('contact.kind')}
        <Ui id="contract.contact.kind">
          <select value={kind} onChange={e => { change(e.target.value); setValue('') }}>
            <option value="phone">{tr('contact.phone')}</option><option value="email">{tr('contact.mail')}</option>
          </select>
        </Ui>
      </label>
      <label>{kind === 'phone' ? tr('contact.number') : tr('contact.email')}
        <Ui id="contract.contact.value">
          <input required name="contact" type={kind === 'phone' ? 'tel' : 'email'}
            pattern={kind === 'phone' ? phonePattern : undefined} value={value}
            onChange={e => setValue(kind === 'phone' ? editPhone(e.currentTarget, value) : e.target.value)} />
        </Ui>
      </label>
      {error && <span role="alert">{error}</span>}
      <div className="line"><Ui id="contract.contact.cancel"><button type="button" onClick={done}>{tr('contact.cancel')}</button></Ui>
        <Ui id="contract.contact.save"><button className="primary" disabled={busy}>{tr('contact.save')}</button></Ui></div>
    </form>
  )
}

export function ContractPerson({ id, name, client = false, locked = false }: {
  id: string; name: string; client?: boolean; locked?: boolean
}) {
  const { can, revision, plugins } = useWorkspace()
  const [adding, add] = useState(false)
  const path = '/people/' + id
  const { data: p, error } = useData<Person>(can('people.read') ? path : null, revision)
  const docs = useData<List<Doc>>(can('people.read') && can('documents.read') ? path + '/documents' : null, revision)
  if (!can('people.read')) return <section className="card padded"><h2>{name}</h2><small>{tr('contact.denied')}</small></section>
  if (!p) return <Wait error={error} />
  const documents = docs.data?.items.filter(d => !d.archived)
  return (
    <div className="deal-people">
      <section className="card padded">
        <div className="line">
          <h2>{p.full_name}</h2>
          {client && <Ui id="contract.open_client"><a href={'#clients/' + p.id}>{tr('contact.client')}</a></Ui>}
        </div>
        {p.client === 'blacklisted' && <span className="status blacklisted">{tr('client.blacklisted')}</span>}
        {name !== p.full_name && <small>{tr('contact.original_name')} {name}</small>}
        <div className="deal-fact"><Cake /><span><small>{tr('contact.birth_date')}</small>{date(p.birth_date)}</span></div>
        <div className="deal-fact"><Home /><span><small>{tr('contact.actual_address')}</small>{p.actual_address || '—'}</span></div>
        <div className="deal-fact"><Home /><span><small>{tr('contact.registration_address')}</small>{p.registration_address || '—'}</span></div>
        {docs.error && <span role="alert">{docs.error}</span>}
        {documents?.map(d => (
          <div className="deal-fact" key={d.id}><IdCard /><span><small>{kindLabel(d.kind,plugins)}</small>{d.series} {d.number}</span></div>
        ))}
        {documents?.length === 0 && <small>{tr('contact.no_documents')}</small>}
      </section>
      <section className="card padded">
        <h2>{tr('contact.title')}</h2>
        {!p.contacts.length && <small>{tr('contact.empty')}</small>}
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
          : <Ui id="contract.contact.add"><button onClick={() => add(true)}><Plus />{tr('contact.add')}</button></Ui>)}
      </section>
    </div>
  )
}
