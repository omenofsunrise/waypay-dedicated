import { useState } from 'react'
import { Paperclip, Plus, X } from 'lucide-react'
import { DateInput } from './DateInput'
import { today } from './client-input'
import { useWorkspace } from './model'
import { Ui } from './Parts'
import { tr } from './terms'
import { kinds, passport, registration } from './documentTypes'

function useDocument(prefix: string, kind: string, optional=false) {
  const { plugins } = useWorkspace()
  return { prefix, kind, options:kinds(plugins), optional }
}
type Fields = { data: ReturnType<typeof useDocument> }

function Numbers({data}: Fields) {
  return <>
    <label data-private="">{tr(data.optional ? 'document.passport_series' : 'document.series')}
      <Ui id="document.series" data={data}><input name={data.prefix+'series'} autoComplete="off" /></Ui>
    </label>
    <label data-private="">{tr(data.optional ? 'document.passport_number' : 'document.number')}
      <Ui id="document.number" data={data}><input name={data.prefix+'number'} autoComplete="off" required={!data.optional} /></Ui>
    </label>
  </>
}

function Issuer({data}: Fields) {
  return <>
    <label>{tr('document.issued_on')}
      <Ui id="document.issued_on" data={data}><DateInput max={today()} name={data.prefix+'issued_on'} /></Ui>
    </label>
    <label>{tr('document.issuer')}
      <Ui id="document.issuer" data={data}><input name={data.prefix+'issuer'} /></Ui>
    </label>
  </>
}

function Files({data,label,required}: Fields & {label:string; required?:boolean}) {
  return <label>{label}
    <Ui id="document.files" data={data}>
      <input type="file" multiple required={required} name={data.prefix+'files'} accept="image/png,image/jpeg,application/pdf" />
    </Ui>
  </label>
}

export function DocumentFields({ prefix='' }: {prefix?:string}) {
  const [kind, select] = useState(prefix ? '' : passport)
  const data = useDocument(prefix,kind)
  const options = prefix ? data.options.filter(o => ![passport,registration].includes(o.value)) : data.options
  const numbered = kind === passport || options.some(o => o.value === kind && o.numbered)
  return <div className="fields document-fields" data-private="">
    <label className="document-type">{tr('document.kind')}
      <Ui id="document.kind" data={data}>
        <select name={kind ? prefix+'kind' : undefined} value={kind} onChange={e => select(e.target.value)}>
          {options.map(item => <option key={item.id} value={item.value}>{item.label}</option>)}
          {kind && !options.some(o => o.value === kind) && <option value={kind}>{kind}</option>}
          <option value="">{tr('document.other')}</option>
        </select>
      </Ui>
    </label>
    {!kind && <label>{tr('document.custom')}
      <Ui id="document.custom" data={data}><input name={prefix+'kind'} required maxLength={120} pattern=".*\S.*" /></Ui>
    </label>}
    {numbered && <><Numbers data={data} /><Issuer data={data} /></>}
    <Files data={data} label={tr('document.files')} required={!numbered} />
  </div>
}

export function PassportNumbers() {
  const data = useDocument('doc:0:',passport,true)
  return <>
    <input type="hidden" name="doc:0:kind" value={passport} data-private="" />
    <Numbers data={data} />
  </>
}

export function InitialDocuments() {
  const main = useDocument('doc:0:',passport,true)
  const address = useDocument('doc:1:',registration,true)
  const [rows,set] = useState<number[]>([])
  return <details className="initial-documents" data-private="">
    <summary><Paperclip />{tr('document.details')}</summary>
    <div className="fields client-addresses">
      <Issuer data={main} />
      <Files data={main} label={tr('document.main')} />
      <input type="hidden" name="doc:1:kind" value={registration} />
      <Files data={address} label={tr('document.registration')} />
    </div>
    {rows.map((id,index) => <div key={id} className="initial-document">
      <DocumentFields prefix={'doc:'+id+':'} />
      <Ui id="client.document.remove" data={{index}}>
        <button type="button" onClick={() => set(rows.filter(n => n!==id))} aria-label={tr('document.clear')}><X /></button>
      </Ui>
    </div>)}
    <div className="line">
      <Ui id="client.document.add">
        <button type="button" disabled={rows.length >= 8} onClick={() => set([...rows,(rows.at(-1) ?? 1)+1])}>
          <Plus />{tr('document.another')}
        </button>
      </Ui>
      <small>{tr('document.hint')}</small>
    </div>
  </details>
}
