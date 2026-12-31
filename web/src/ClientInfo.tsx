import { kindLabel } from './documentTypes'
import { tr } from './terms'
import { Ui } from './Parts'
import { useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ChevronRight, X, Phone, Mail, Cake, IdCard, MapPin } from 'lucide-react'
import { ClientContracts, type Person, type Doc } from './Clients'
import { Comments } from './Comments'
import { date, useData } from './api'
import { formatPhone } from './client-input'
import { useWorkspace, type List } from './model'

type PreviewPerson = Pick<Person, 'id' | 'full_name' | 'contacts' | 'client' | 'birth_date'> & Partial<Person>
export function PersonSummary({ person: p }: { person: PreviewPerson }) {
  const phone = p.contacts.find(c => c.kind === 'phone' && c.primary)?.value
    || p.contacts.find(c => c.kind === 'phone')?.value
  const contact = phone ? formatPhone(phone) || phone : p.contacts[0]?.value
  return <span className="person-summary">
    <strong>{p.full_name}</strong>
    {p.client === 'blacklisted' && <span className="status blacklisted">{tr('client.blacklisted')}</span>}
    {(contact || p.birth_date) && <small>{[contact, p.birth_date && date(p.birth_date)].filter(Boolean).join(' · ')}</small>}
  </span>
}

export function ClientInfo({ person, onPick, customer = true, compact }: {
  person: PreviewPerson; onPick?: () => void; customer?: boolean; compact?: boolean
}) {
  const { can, revision, plugins } = useWorkspace()
  const ref = useRef<HTMLDialogElement>(null)
  const [open, show] = useState(false)
  useLayoutEffect(() => {
    if (!open) return
    ref.current?.showModal()
    ref.current?.focus({ preventScroll: true })
  }, [open])
  const path = '/people/' + person.id
  const fresh = useData<Person>(open ? path : null, revision)
  const docs = useData<List<Doc>>(open && can('documents.read') ? path + '/documents' : null, revision)
  const p = fresh.data ?? person
  return <>
    <Ui id="person.preview" data={person}>
      <button type="button" className={compact ? "person-card" : "person-info"} aria-haspopup="dialog"
        aria-label={(tr('preview.details_for') + " ") + person.full_name}
        onClick={() => show(true)}>
        {compact ? <><PersonSummary person={person} /><ChevronRight /></> : tr('preview.details')}
      </button>
    </Ui>
    {open && createPortal(<dialog className="person-preview" ref={ref} aria-label={(tr('preview.title') + " ") + person.full_name}
      onClose={() => show(false)} onClick={e => { if (e.target === e.currentTarget) ref.current?.close() }}>
        <header>
          <div className="preview-heading">
            <h2>{p.full_name}</h2>
            {p.client === 'blacklisted' && <span className="status blacklisted">{tr('client.blacklisted')}</span>}
          </div>
          <Ui id="person.close"><button type="button" aria-label={tr('preview.close')} onClick={() => ref.current?.close()}><X /></button></Ui>
        </header>
        <div className="person-details">
          <div className="preview-facts">
            {p.contacts.map(c => <a key={c.kind + c.value}
              href={(c.kind === 'phone' ? 'tel:' : 'mailto:') + c.value}>
              {c.kind === 'phone' ? <Phone /> : <Mail />}
              {c.kind === 'phone' ? formatPhone(c.value) || c.value : c.value}
            </a>)}
            {p.birth_date && <span><Cake />{date(p.birth_date)}</span>}
            {p.actual_address && <span><MapPin />{tr('preview.address')} {p.actual_address}</span>}
            {p.registration_address && <span><MapPin />{tr('preview.registration')} {p.registration_address}</span>}
            {docs.data?.items.filter(d => !d.archived).map(d =>
              <span key={d.id}><IdCard />{kindLabel(d.kind,plugins)} {d.series} {d.number}</span>)}
            {(fresh.error || docs.error) && <p role="alert">{fresh.error || docs.error}</p>}
          </div>
          {p.client_id && <>
            {can('sales.read') && <ClientContracts id={p.client_id} preview />}
            <Comments subject="clients" id={p.client_id} readOnly />
          </>}
        </div>
        <footer className="actions">
          <Ui id="person.back"><button type="button" onClick={() => ref.current?.close()}>{onPick ? tr('preview.back') : tr('preview.draft')}</button></Ui>
          {onPick && <Ui id="person.select"><button type="button" className="primary" onClick={() => {
            ref.current?.close()
            onPick()
          }}>{customer ? tr('preview.pick') : tr('preview.guarantor')}</button></Ui>}
        </footer>
    </dialog>, document.body)}
  </>
}
