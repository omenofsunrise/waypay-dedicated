import { useContextMenu } from './useContextMenu'
import { ru } from './ru'
import { tr, locale } from './terms'
import { Comments } from './Comments'
import { usePagedApi, type ListPage } from './InfiniteList'
import { NameInput } from './NameInput'
import { PaymentMethod } from './PaymentMethod'
import { ContractPerson } from './ContractPeople'
import { PaymentTables, Goods, Related } from './ContractPanels'
import { scheduleRows } from './schedule-rows'
import { Register, Favorite, type Summary } from './Contracts'
import { numberingPath, type Numbering } from './Settings'
import { DateInput } from './DateInput'
import { useRef, useState, type FormEvent } from 'react'
import { Search, ArrowLeftRight, ArrowLeft, MessageSquareText, FileX2, Plus, X, ChevronDown, ChevronRight, UserRound, Wallet, Package, ShieldCheck } from 'lucide-react'
import { api, date, terminationDate, money, useData, message, field } from './api'
import { useWorkspace } from './model'
import { extraFields } from './extra-fields'
import { Ui, Wait, Title, Page } from './Parts'
import { ClientInfo, PersonSummary } from './ClientInfo'
import { ClientEditor, type Person } from './Clients'
import { useDraft, useDraftForm } from './drafts'
import { rubles } from './rubles'
import { RublesInput } from './RublesInput'
import { calculateDeposit, calculatePrice, monthlyPayment, emptyPrice, type Deposit, type Price, type Unit } from './pricing'
import './sales.css'
import './deal.css'

type Item = { name: string; quantity: number; buy: number; sell: number }
type Terms = {
  signed: string
  months: number
  first: string
  initial: number
  items: Item[]
}
type Draft = Terms & {
  investor_id: string
  client_id: string
  new_guarantors: {
    first_name: string
    last_name: string
    middle_name: string
    phone: string
  }[]
  guarantors: string[]
}
type Plan = {
  quote?: string
  conditions?: Terms
  customer: string
  cost: number
  total: number
  lines: { num: number; amount: number; due: string }[]
}
export type Contract = Summary &
  Terms & {
    extra: Record<string, string>
    person_id: string
    related_total: number
    payments_total: number
    related: Pick<Summary, 'id' | 'signed' | 'number' | 'balance' | 'overdue'>[]
    lines: { num: number; due: string; original_due?: string; covered?: number; original_amount?: number; amount: number; note: string }[]
    adjustments_total: number
    adjustments: { id: string; num: number; delta: number; reason: string; actor: string; changed_at: string; module: string }[]
    payments: { id: string; account: string; reversed?: { date: string; memo: string; author: string }; extra: Record<string, string>; method: string; method_label?: string; note: string; is_initial: boolean; paid_on: string; amount: number; author: string; recorded_at: string }[]
    guarantors: { person_id: string; name: string }[]
    author: string
  }
const today = () =>
  new Date().toLocaleDateString('sv-SE', { timeZone: 'Europe/Moscow' })
function nextMonth(s: string) {
  const d = new Date(s)
  const last = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 2, 0))
  last.setUTCDate(Math.min(last.getUTCDate(), d.getUTCDate()))
  return last.toISOString().slice(0, 10)
}
export function Sales({ path }: { path: string }) {
  const { can } = useWorkspace()
  const [page, params] = path.split('?')
  const q = new URLSearchParams(params)
  const create = can('sales.create') && can('people.read')
  return (
    <div className="sales">
      {page === 'new' || page === 'new/client' || page === 'new/guarantor' ? (
        create ? (
          <NewSale
            key={params}
            person={q.get('person')}
            adding={page === 'new/client' ? 'client' : page === 'new/guarantor' ? 'guarantor' : false}
            draftHash={'#sales/new' + (params ? '?' + params : '')}
          />
        ) : (
          <p role="alert">{tr('contract.error.permission')}</p>
        )
      ) : page && page !== 'list' ? (
        <Details key={path} id={page} query={q} />
      ) : (
        <Register key={path} query={q} create={create} />
      )}
    </div>
  )
}
function SelectedGuarantor({ person, remove }: {
  person: Pick<Person, 'id' | 'full_name'>; remove: () => void
}) {
  const { data, error } = useData<Person>('contacts' in person ? null : '/people/' + person.id)
  const full = 'contacts' in person ? person as Person : data
  return <div className="selected-guarantor">
    {full ? <ClientInfo compact customer={false} person={full} /> :
      <span>{person.full_name}{error && <small role="alert">{error}</small>}</span>}
    <Ui id="guarantor.remove">
      <button className="party-remove" type="button" onClick={remove}
        title={tr('guarantor.remove')} aria-label={(tr('guarantor.remove') + " ") + person.full_name}><X /></button>
    </Ui>
  </div>
}

function Picker({
  q, set, collapse,
  customer = false,
  exclude,
  pick,
}: {
  q: string
  collapse?: () => void
  set: (value: string) => void
  customer?: boolean
  exclude: string[]
  pick: (p: Person) => void
}) {
  const { data, more } = usePagedApi<ListPage<Person>>(
    q.trim() ? (customer ? '/clients?' : '/people?') +
      'search=' + encodeURIComponent(q.trim()) : null, 0, 10,
  )
  const options = data?.items.filter((p) => !exclude.includes(p.id))
  return (
    <div className="sale-picker">
      <div className="party-search">
        <Search />
        <Ui id={customer ? 'contract.field.client' : 'contract.field.guarantor'}>
          <input
            aria-label={customer ? tr('contract.search_client') : tr('contract.search_guarantor')}
            placeholder={tr('contract.search_placeholder')}
            autoFocus={!!collapse}
            autoComplete="off"
            value={q}
            onChange={(e) => set(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') e.preventDefault()
            }}
          />
        </Ui>
        {(q || collapse) && <Ui id="person.clear"><button type="button" className="party-remove"
          aria-label={q ? tr('contract.clear_search') : tr('contract.close_search')}
          onClick={() => q ? set('') : collapse?.()}><X /></button></Ui>}
      </div>
      {q.trim() && <div className="sale-picker-results">
        {!more && options?.length === 0 && <small>{tr('contract.no_match')}</small>}
        {options?.map((p) => (
          <div className="person-result" key={p.id}>
            <Ui id="person.pick" data={p}>
              <button type="button" className="person-pick" onClick={() => { pick(p); set('') }}>
                <PersonSummary person={p} />
              </button>
            </Ui>
            <ClientInfo person={p} onPick={() => { pick(p); set('') }} customer={customer} />
          </div>
        ))}
        {more}
      </div>}
    </div>
  )
}
const integerInput = {
  inputMode: 'numeric',
  onBeforeInput(event) {
    if (/\D/.test(event.data)) event.preventDefault()
  },
  onPaste(event) {
    if (!/^\d+$/.test(event.clipboardData.getData('text'))) event.preventDefault()
  },
  onDrop(event) {
    event.preventDefault()
  },
} satisfies React.InputHTMLAttributes<HTMLInputElement>

type SaleProps = {
  person: string | null
  adding: false | 'client' | 'guarantor'
  draftHash: string
}

type SaleState = {
  clientSearch?: string
  guarantorSearch?: string
  investor?: string
  personId: string | null
  unit?: Unit
  deposit?: Deposit
  prices?: Record<number, Price>
  rows: number[]
  fresh: number[]
  people: Pick<Person, 'id' | 'full_name'>[]
  signed: string
}

function NewSale(props: SaleProps) {
  const [version, reset] = useState(0)
  return <SaleForm key={version} {...props} reset={() => reset(version + 1)} />
}

function SaleForm({ person, adding, draftHash, reset }: SaleProps & { reset: () => void }) {
  const { data: numbering } = useData<Numbering>(adding ? null : numberingPath)
  const storage = useDraft<SaleState>('sale:' + (person || ''), (v) =>
    (v.clientSearch === undefined || typeof v.clientSearch === 'string') &&
    (v.guarantorSearch === undefined || typeof v.guarantorSearch === 'string') &&
    (v.personId === null || typeof v.personId === 'string') &&
    typeof v.signed === 'string' && (!v.signed || Number.isFinite(Date.parse(v.signed))) &&
    Array.isArray(v.rows) && v.rows.length > 0 && v.rows.length <= 100 &&
    v.rows.every(Number.isSafeInteger) &&
    (!v.deposit || (typeof v.deposit.value === 'string' &&
      ['percent', 'amount'].includes(v.deposit.source))) &&
    (!v.prices || v.rows.every(i => {
      const row = v.prices?.[i]
      return row && typeof row.buy === 'string' && typeof row.value === 'string' &&
        typeof row.quantity === 'string' && ['amount', 'percent', 'sell'].includes(row.source)
    })) &&
    Array.isArray(v.fresh) && v.fresh.every(Number.isSafeInteger) &&
    Array.isArray(v.people) && v.people.length + v.fresh.length <= 20 &&
    v.people.every(p => typeof p.id === 'string' && typeof p.full_name === 'string'),
  )
  const saved = storage.initial.data?.extra
  const [clientSearch, searchClient] = useState(saved?.clientSearch ?? '')
  const [guarantorSearch, searchGuarantor] = useState(saved?.guarantorSearch ?? '')
  const [openedHere, setOpenedHere] = useState(false)
  const [personId, setPersonId] = useState(saved ? saved.personId : person)
  function returnToSale() {
    if (openedHere) history.back()
    else location.replace(draftHash)
  }

  const preset = useData<Person>(
    personId ? '/people/' + encodeURIComponent(personId) : null,
  )
  const [selected, select] = useState<Person | null>()
  const client = selected === undefined ? preset.data : selected
  const { can, scrollToTop } = useWorkspace()
  const [investor, choose] = useState(saved?.investor ?? '')
  const options = useData<{id: string; name: string}[]>('/sales/investor-options')
  // Сохраняем поручителей из старых черновиков с полями внутри договора.
  const [fresh, add] = useState<number[]>(saved?.fresh ?? [])
  const [finding, findMore] = useState(Boolean(guarantorSearch))
  const [people, setPeople] = useState<SaleState['people']>(saved?.people ?? [])
  const [rows, setRows] = useState(saved?.rows ?? [1])
  const [unit, setUnit] = useState<Unit>(saved?.unit === 'percent' ? 'percent' : 'amount')
  const [prices, setPrices] = useState<Record<number, Price>>(() => {
    const fields = storage.initial.data?.fields
    return saved?.prices ?? Object.fromEntries(rows.map(i => [i, {
      ...emptyPrice,
      buy: fields?.['buy' + i] ?? '',
      value: fields?.['sell' + i] ?? '',
      quantity: fields?.['quantity' + i] ?? '1',
    }]))
  })
  function updatePrice(i: number, patch: Partial<Price>) {
    setPrices(prev => ({ ...prev, [i]: { ...prev[i]!, ...patch } }))
  }
  const items = rows.map(i => ({ i, ...calculatePrice(prices[i]!, unit) }))
  const total = items.reduce((sum, item) => sum + item.total, 0)
  const [deposit, setDeposit] = useState<Deposit>(() => saved?.deposit ?? {
    source: 'amount',
    value: storage.initial.data?.fields.initial ?? '0',
  })
  const initial = calculateDeposit(total, deposit)
  const [months, setMonths] = useState(storage.initial.data?.fields.months ?? '12')
  const monthly = monthlyPayment(total, initial.amount, Number(months))
  const [review, setReview] = useState<{
    draft: Draft
    plan: Plan & { guarantors: string[] }
    key: string
  }>()
  const [busy, working] = useState(false),
    [error, fail] = useState('')
  const [signed, sign] = useState(() => saved?.signed ?? today())
  const draft = useDraftForm(storage, {
    personId: selected === undefined ? personId : selected?.id ?? null,
    rows, fresh, signed, prices, unit, deposit, investor, clientSearch, guarantorSearch,
    people: people.map(({ id, full_name }) => ({ id, full_name })),
  }, reset, busy, !adding && !openedHere)
  async function preview(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!client?.client_id) {
      fail(tr('contract.error.choose_client'))
      return
    }
    const d = new FormData(e.currentTarget)
    fail('')
    working(true)
    try {
      const draft = {
        extra: extraFields(d),
        client_id: client.client_id,
        new_guarantors: fresh.map((i) => ({
          first_name: field(d, 'first_name' + i),
          last_name: field(d, 'last_name' + i),
          middle_name: field(d, 'middle_name' + i),
          phone: field(d, 'phone' + i),
        })),
        guarantors: people.map((p) => p.id),
        signed,
        months: Number(field(d, 'months')),
        initial: rubles(initial.amount),
        investor_id: investor,
        first: field(d, 'first'),
        items: rows.map((i) => ({
          name: field(d, 'name' + i),
          quantity: Number(field(d, 'quantity' + i)),
          buy: rubles(field(d, 'buy' + i)),
          sell: rubles(field(d, 'sell' + i)),
        })),
      }
      if (draft.initial > 0 && !can('sales.pay'))
        throw Error(tr('contract.error.advance_access'))
      if (!investor) throw Error(tr('contract.error.investor'))
      if (total > 0 && draft.initial >= total)
        throw Error(tr('contract.error.advance'))
      const plan = await api<Plan & { guarantors: string[] }>(
        '/sales/preview',
        draft,
      )
      setReview({ draft, plan, key: crypto.randomUUID() })
      scrollToTop?.()
    } catch (e) {
      fail(message(e))
    } finally {
      working(false)
    }
  }
  async function confirm() {
    if (!review) return
    working(true)
    fail('')
    try {
      const result = await api<{ id: string }>(
        '/sales',
        { ...review.draft, quote: review.plan.quote || undefined, lines: review.plan.lines },
        'POST',
        review.key,
      )
      draft.clear()
      location.hash = 'sales/' + result.id
    } catch (e) {
      fail(message(e))
    } finally {
      working(false)
    }
  }
  return (
    <>
      {adding && (
        <div className="directory">
          <Ui id="contract.back_to_draft">
            <button type="button" className="back" onClick={returnToSale}>
              <ArrowLeft /> {tr('contract.back_to_draft')}
            </button>
          </Ui>
          {adding === 'guarantor' && people.length + fresh.length >= 20 ? (
            <Wait error={tr('contract.error.guarantor_limit')} />
          ) : can('people.manage') ? (
            <ClientEditor
              key={adding}
              kind={adding}
              notifyRestore={!openedHere}
              cancel={returnToSale}
              onCreated={(id, full_name) => {
                if (adding === 'guarantor') {
                  searchGuarantor('')
                  findMore(false)
                  setPeople(existing => [...existing, { id, full_name }])
                } else {
                  searchClient('')
                  setPersonId(id)
                  select(undefined)
                }
                fail('')
                returnToSale()
              }}
            />
          ) : (
            <Wait error={adding === 'guarantor' ? tr('contract.error.create_client') : tr('contract.error.create_guarantor')} />
          )}
        </div>
      )}
      <div hidden={!!adding} className={review ? undefined : 'sale-create'}>
        <div className="sale-heading">
          <Ui id="contract.back_to_list">
            <a className="sale-return" href="#sales" aria-label={tr('contract.back_to_list')} title={tr('contract.back_to_list')}>
              <ArrowLeft />
            </a>
          </Ui>
          <Title actions={draft.notice}>
            {review ? tr('contract.review') : tr('contract.create_title')}
            {numbering && <span title={tr('contract.number_hint')}> №{numbering.current + 1}</span>}
          </Title>
        </div>
        <div hidden={!!review}>
          <form {...draft.formProps} onSubmit={preview}>
            <fieldset disabled={busy}>
              <section className="card padded sale-parties">
                <div className="sale-party">
                  <div className="line">
                    <h2>{tr('contract.client')}</h2>
                    {client ? <Ui id="contract.change_client"><button className="party-link" type="button" onClick={() => select(null)}>
                      <ArrowLeftRight /> {tr('contract.change_client')}
                    </button></Ui> : can('people.manage') && (
                      <Ui id="contract.new_client">
                        <a
                          href={draftHash.replace('#sales/new', '#sales/new/client')}
                          onClick={() => setOpenedHere(true)}
                        >
                          <Plus /> {tr('contract.new_client')}
                        </a>
                      </Ui>
                    )}
                  </div>
                  {client ? (
                    <ClientInfo compact person={client} />
                  ) : (
                    <Picker
                      customer q={clientSearch} set={searchClient}
                      exclude={people.map((p) => p.id)}
                      pick={select}
                    />
                  )}
                  {preset.error && selected === undefined && (
                    <p role="alert">{preset.error}</p>
                  )}
                </div>
                <div className="sale-party">
                  <div className="line">
                    <h2>{tr('contract.guarantors')}</h2>
                    {can('people.manage') && people.length + fresh.length < 20 && (
                      <Ui id="contract.new_guarantor">
                        <a
                          href={draftHash.replace('#sales/new', '#sales/new/guarantor')}
                          onClick={() => setOpenedHere(true)}
                        >
                          <Plus /> {tr('contract.new_guarantor')}
                        </a>
                      </Ui>
                    )}
                  </div>
                  {people.map(p => <SelectedGuarantor key={p.id} person={p}
                    remove={() => setPeople(people.filter(v => v !== p))} />)}
                  {people.length + fresh.length < 20 && (
                    people.length && !finding ? (
                      <Ui id="contract.more_guarantors">
                        <button type="button" className="party-link" onClick={() => findMore(true)}>
                          <Search /> {tr('contract.more_guarantors')}
                        </button>
                      </Ui>
                    ) : <Picker
                      q={guarantorSearch} set={searchGuarantor}
                      collapse={people.length ? () => findMore(false) : undefined}
                      exclude={[client?.id || '', ...people.map((p) => p.id)]}
                      pick={p => { setPeople([...people, p]); findMore(false) }}
                    />
                  )}
                </div>
                <div className="sale-party sale-investor">
                  <div className="line">
                    <h2 id="sale-investor-title">{tr('contract.investor')}</h2>
                  </div>
                  <div className="sale-investor-select">
                    <Ui id="contract.field.investor" data={investor}>
                      <select aria-labelledby="sale-investor-title" required value={investor} onChange={e => choose(e.target.value)}>
                        <option value="" disabled>{tr('contract.error.investor')}</option>
                        {options.data?.map(i => <option key={i.id} value={i.id}>{i.name}</option>)}
                      </select>
                    </Ui>
                    <ChevronDown aria-hidden="true" />
                  </div>
                  {options.error && <small role="alert">{options.error}</small>}
                </div>
                {fresh.map((i) => (
                  <div className="fields" key={i}>
                    <label>
                      {tr('guarantor.last_name')}
                      <Ui id="guarantor.last_name"><NameInput name="last_name" suffix={i} /></Ui>
                    </label>
                    <label>
                      {tr('guarantor.first_name')}
                      <Ui id="guarantor.first_name"><NameInput name="first_name" suffix={i} /></Ui>
                    </label>
                    <label>
                      {tr('guarantor.middle_name')}
                      <Ui id="guarantor.middle_name"><NameInput name="middle_name" suffix={i} /></Ui>
                    </label>
                    <label>
                      {tr('guarantor.phone')}
                      <Ui id="guarantor.phone">
                        <input type="tel" name={'phone' + i} required
                          onChange={event => {
                            const input = event.currentTarget
                            input.value = input.value.replace(/[^0-9+() -]/g, '').replace(/(?!^)\+/g, '')
                          }} />
                      </Ui>
                    </label>
                    <Ui id="guarantor.remove_draft">
                      <button
                        type="button"
                        onClick={() => add(fresh.filter((k) => k !== i))}
                      >
                        {tr('guarantor.remove_draft')}
                      </button>
                    </Ui>
                  </div>
                ))}
              </section>
              <section className="card padded">
                <div className="line">
                  <h2>{tr('contract.goods')}</h2>
                  <div className="markup-unit" role="group" aria-label={tr('contract.prices.unit')}>
                    <Ui id="goods.percent">
                      <button type="button" aria-pressed={unit === 'percent'}
                        onClick={() => setUnit('percent')}>%</button>
                    </Ui>
                    <Ui id="goods.amount">
                      <button type="button" aria-pressed={unit === 'amount'}
                        onClick={() => setUnit('amount')}>₽</button>
                    </Ui>
                  </div>
                </div>
                {items.map(({ i, markup, sell }) => (
                  <div key={i} className="sale-item">
                    <label>
                      {tr('contract.prices.name')}
                      <Ui id="goods.name"><input required name={'name' + i} /></Ui>
                    </label>
                    <label>
                      {tr('contract.prices.quantity')}
                      <Ui id="goods.quantity">
                        <input
                          required
                          type="number" {...integerInput}
                          min="1"
                          max="100000"
                          data-price=""
                          value={prices[i]!.quantity}
                          onChange={e => updatePrice(i, { quantity: e.target.value })}
                          name={'quantity' + i}
                        />
                      </Ui>
                    </label>
                    <label>
                      {tr('contract.prices.buy')}
                      <Ui id="goods.buy">
                        <RublesInput name={'buy' + i} value={prices[i]!.buy}
                          onEdit={buy => updatePrice(i, { buy })} />
                      </Ui>
                    </label>
                    <label>
                      {tr('contract.prices.markup')} {unit === 'percent' ? '%' : tr('contract.prices.rubles')}
                      <Ui id="goods.markup">
                        <RublesInput name={'markup' + i} value={markup} placeholder="0"
                          onEdit={value => updatePrice(i, { source: unit, value })} />
                      </Ui>
                    </label>
                    <label>
                      {tr('contract.prices.sell')}
                      <Ui id="goods.sell">
                        <RublesInput name={'sell' + i} value={sell}
                          onEdit={value => updatePrice(i, { source: 'sell', value })} />
                      </Ui>
                    </label>
                    {rows.length > 1 && (
                      <Ui id="goods.remove">
                        <button
                          type="button"
                          aria-label={tr('contract.prices.remove')}
                          onClick={() => {
                            const next = { ...prices }
                            delete next[i]
                            setPrices(next)
                            setRows(rows.filter(r => r !== i))
                          }}
                        >
                          <X />
                        </button>
                      </Ui>
                    )}
                  </div>
                ))}
                <div className="sale-products-footer">
                  {rows.length < 100 && (
                    <Ui id="goods.add">
                      <button
                        type="button"
                        onClick={() => {
                          const id = Math.max(...rows) + 1
                          setPrices({ ...prices, [id]: emptyPrice })
                          setRows([...rows, id])
                        }}
                      >
                        <Plus />
                        {tr('contract.prices.add')}
                      </button>
                    </Ui>
                  )}
                  <div className="sale-total">
                    <span>{tr('contract.prices.total')}</span>
                    <b>{money(total)}</b>
                  </div>
                </div>
              </section>
              <section className="card padded">
                <h2>{tr('contract.terms')}</h2>
                <div className="fields sale-terms">
                  <Page route="contract.field.signed" data={{ signed, total, value: signed, onEdit: sign }}>
                    <label>
                      {tr('contract.field.signed')}
                      <DateInput
                        name="signed"
                        defaultValue={signed}
                        onDate={sign}
                        max={today()}
                        required
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.initial" data={{ signed, total, value: initial.amount, onEdit: (value: string) => setDeposit({ source: 'amount', value }) }}>
                    <label>
                      {tr('contract.field.initial')}
                      <RublesInput
                        name="initial"
                        value={initial.amount}
                        onEdit={value => setDeposit({ source: 'amount', value })}
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.initial_percent" data={{ signed, total, value: initial.percent, onEdit: (value: string) => setDeposit({ source: 'percent', value }) }}>
                    <label>
                      {tr('contract.field.initial_percent')}
                      <RublesInput
                        name="initial_percent"
                        value={initial.percent}
                        placeholder="0"
                        onEdit={value => setDeposit({ source: 'percent', value })}
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.first" data={{ signed, total }}>
                    <label>
                      {tr('contract.field.first')}
                      <DateInput
                        key={signed}
                        min={signed ? new Date(Date.parse(signed) + 86400000).toISOString().slice(0, 10) : undefined}
                        defaultValue={nextMonth(signed || today())}
                        name="first"
                        required
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.months" data={{ signed, total, value: months, onEdit: setMonths }}>
                    <label>
                      {tr('contract.field.months')}
                      <input
                        type="number" {...integerInput}
                        min="1"
                        max="120"
                        name="months"
                        value={months}
                        onChange={e => setMonths(e.target.value)}
                        required
                      />
                    </label>
                  </Page>
                  <div className="sale-calculation">
                    <Ui id="contract.monthly" data={{ total, initial: initial.amount, months: Number(months), monthly }}>
                      <output className="sale-monthly" aria-live="polite" title={tr('contract.monthly_hint')}>
                        <span>{tr('contract.monthly')}</span>
                        <strong>{monthly === null ? '—' : '≈ ' + money(monthly)}</strong>
                      </output>
                    </Ui>
                    <Ui id="contract.calculate"><button className="primary">{tr('contract.calculate')} <ChevronRight /></button></Ui>
                  </div>
                </div>
              </section>
              <Page route="contract.create.fields" data={{ signed, total }} />
            </fieldset>
          </form>
        </div>
        {review && (
          <>
            {review.plan.quote && <p role="status">{tr('contract.quote')}</p>}
            {client && <div className="line card padded">
              <PersonSummary person={client} />
              <ClientInfo person={client} />
            </div>}
            <Overview
              terms={review.plan.conditions ?? review.draft}
              plan={review.plan}
              names={review.plan.guarantors}
            />
            <p>{tr('contract.review_investor', { investor: options.data?.find(i => i.id === review.draft.investor_id)?.name, amount: money(review.draft.items.reduce((sum, i) => sum + i.buy * i.quantity, 0)) })}</p>
            <p>{tr('contract.confirm_warning')}</p>
            <div className="actions">
              <Ui id="contract.revise">
                <button
                  disabled={busy}
                  onClick={() => {
                    setReview(undefined)
                    fail('')
                    scrollToTop?.()
                  }}
                >
                  {tr('contract.revise')}
                </button>
              </Ui>
              <Ui id="contract.create" data={review}>
                <button disabled={busy} className="primary" onClick={confirm}>
                  {tr('contract.create')}
                </button>
              </Ui>
            </div>
          </>
        )}
        {error && <p role="alert">{error}</p>}
      </div>
    </>
  )
}
function Overview({
  terms: t,
  plan: p,
  names,
}: {
  terms: Terms
  plan: Plan
  names: string[]
}) {
  return (
    <>
      <section className="card padded">
        <div className="line">
          <h2>{p.customer}</h2>{tr('contract.signed')} {date(t.signed)}
        </div>
        {t.items.map((v, i) => (
          <div className="sale-line" key={i}>
            <span>
              {v.name}
              <small>
                {v.quantity} {tr('contract.prices.pieces')} {money(v.sell)} {tr('contract.prices.cost')} {money(v.buy)}
              </small>
            </span>
            <b>{money(v.quantity * v.sell)}</b>
          </div>
        ))}
        <div className="fields">
          <span>
            <small>{tr('contract.cost')}</small>
            {money(p.cost)}
          </span>
          <span>
            <small>{tr('contract.markup')}</small>
            {money(p.total - p.cost)}
          </span>
          <span>
            <small>{tr('contract.price')}</small>
            <b>{money(p.total)}</b>
          </span>
        </div>
        <p>{tr('contract.guarantor_list')} {names.join(', ') || tr('contract.none')}</p>
      </section>
      <section className="card padded">
        <div className="line">
          <h2>{tr('schedule.title')}</h2>
          {tr('contract.months', { count: t.months })}
        </div>
        {p.lines.map((l) => (
          <div className="sale-line" key={l.num}>
            <span>
              {l.num ? '№ ' + l.num : tr('contract.initial')} · {date(l.due)}
            </span>
            <b>{money(l.amount)}</b>
          </div>
        ))}
        <div className="sale-line">
          <b>{tr('contract.total')}</b>
          <b>{money(p.total)}</b>
        </div>
      </section>
    </>
  )
}
const panels = [
  [ru['contract.tab.client'], UserRound, 'contract.tab.client'],
  [ru['contract.tab.payments'], Wallet, 'contract.tab.payments'],
  [ru['contract.tab.goods'], Package, 'contract.tab.goods'],
  [ru['contract.tab.guarantors'], ShieldCheck, 'contract.tab.guarantors'],
  [ru['contract.tab.comments'], MessageSquareText, 'contract.tab.comments'],
] as const

function Details({ id, query }: { id: string; query: URLSearchParams }) {
  const { revision, reload, can, user, plugins, returnList } = useWorkspace()
  const menu = useContextMenu('contract')
  const tabs = plugins.flatMap(p => p.layers ?? []).filter(l => l.tab)
    .sort((a, b) => a.order - b.order || a.route.localeCompare(b.route))
  const [selected, setPanel] = useState<string>(query.get('panel') === 'comments' ? ru['contract.tab.comments'] : query.get('panel') === 'payments' ? ru['contract.tab.payments'] : ru['contract.tab.client'])
  const custom = tabs.find(l => l.route === selected)
  const panel = custom || panels.some(([label]) => label === selected) ? selected : ru['contract.tab.client']
  const staff = useData<{items: {platform_user_id?: string; full_name: string}[]}>(
    can('employees.read') ? '/employees' : null, revision,
  )
  const path = '/sales/' + encodeURIComponent(id)
  const terminated = query.get('filter') === 'terminated'
  const { data: s, error } = useData<Contract>(path + '?limit=30' + (terminated ? '&filter=terminated' : ''), revision)
  const home = query.get('from') === 'overview'
  const returnTo = home ? '#overview' : returnList ? '#' + returnList : '#sales/list?' + query
  const backLabel = home ? tr('contract.home') : returnList?.startsWith('clients/') ? tr('contract.back_client') : returnList?.startsWith('investors') ? tr('contract.finance') : tr('contract.back')
  const termination = useRef<HTMLDialogElement>(null)
  const [terminationError, setTerminationError] = useState('')
  async function terminate() {
    if (!s || busy) return
    set(true)
    fail('')
    try {
      await api(path + '/terminate', {})
      location.replace('#sales/list?filter=terminated')
    } catch (e) {
      setTerminationError(message(e))
      set(false)
    }
  }
  const [issue, fail] = useState(''),
    [busy, set] = useState(false)
  const [key, setKey] = useState(() => crypto.randomUUID())
  async function pay(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!s || busy) return
    const form = e.currentTarget
    const d = new FormData(form)
    if (!field(d, 'method')) {
      form.querySelector<HTMLButtonElement>('.method-trigger')?.click()
      return
    }
    set(true)
    fail('')
    try {
      const amount = rubles(field(d, 'amount'))
      const advance = s.initial - s.initial_paid
      const isInitial = field(d, 'purpose') === 'initial'
      if (amount <= 0 || amount > (isInitial ? advance : s.balance - advance))
        throw Error(tr('payment.error.amount'))
      await api(path + '/payments', {
        is_initial: isInitial,
        extra: extraFields(d), amount, paid_on: field(d, 'paid_on'), method: field(d, 'method'), note: field(d, 'note'),
      }, 'POST', key)
      form.reset()
      setKey(crypto.randomUUID())
      reload()
    } catch (e) {
      fail(message(e))
    } finally {
      set(false)
    }
  }
  const actor = (id: string) => staff.data?.items.find(e => e.platform_user_id === id)?.full_name
    || (id === user.user_id ? tr('contract.me') : tr('contract.employee'))
  if (!s) return <><Ui id="contract.back"><a className="back" href={returnTo}><ArrowLeft />{backLabel}</a></Ui><Wait error={error} /></>
  const rows = scheduleRows(s, today())
  const actions = menu(s, '№' + s.number + ' · ' + s.customer)
  const days = rows.find(row => row.days > 0)?.days ?? 0
  const status = terminated ? tr('contract.terminated') : !s.balance ? tr('contract.closed') : s.overdue ? tr('contract.overdue') : tr('contract.active')
  return (
    <Page route="contract" data={s}>
    <div className="deal">
      <Ui id="contract.back"><a className="back" href={returnTo}><ArrowLeft />{backLabel}</a></Ui>
      <Title actions={<Page route="contract.actions" data={s}>{!terminated && <>
        <Favorite sale={s} updated={reload} />
        {can('sales.terminate') && (
          <Ui id="contract.terminate" data={s}>
            <button className="danger" disabled={busy} onClick={() => {
              setTerminationError('')
              termination.current?.showModal()
            }}>{tr('contract.terminate')}</button>
          </Ui>
        )}
      </>}{actions.button}</Page>}>{tr('contract.title')}{s.number}</Title>
      {!terminated && can('sales.terminate') && (
        <dialog ref={termination} key={id} className="termination" aria-labelledby="termination-title"
          aria-describedby="termination-effects" onCancel={e => { if (busy) e.preventDefault() }}>
          <div className="termination-heading">
            <FileX2 aria-hidden="true" />
            <div>
              <h2 id="termination-title">{tr('contract.terminate.question', { number: s.number })}</h2>
              <small>{s.customer}</small>
            </div>
          </div>
          <div id="termination-effects">
            {s.balance > 0 && <p>{tr('contract.terminate.amount')} <strong>{money(s.balance)}</strong> {tr('contract.terminate.effect')}</p>}
            <p>{tr('contract.terminate.cash')}</p>
            <strong>{tr('contract.terminate.warning')}</strong>
          </div>
          {terminationError && <p role="alert">{terminationError}</p>}
          <div className="termination-buttons">
            <Ui id="contract.terminate.cancel"><button type="button" disabled={busy} onClick={() => termination.current?.close()}>{tr('contract.terminate.back')}</button></Ui>
            <Ui id="contract.terminate.confirm" data={s}>
              <button className="danger" disabled={busy} onClick={terminate}>
                {busy ? tr('contract.terminate.pending') : tr('contract.terminate')}
              </button>
            </Ui>
          </div>
        </dialog>
      )}
      <Page route="contract.summary" data={s}>
      <section className="card padded deal-summary" onContextMenu={actions.context}>
        <div className="line">
          <h2>{s.customer}</h2>
          <small>{tr('contract.investor_name', { name: s.investor_name })}</small>
          {Object.entries(s.stages ?? {}).map(([module, stage]) =>
            <span className="contract-stage" key={module} title={module}>{stage.label}</span>)}
          <span className={'contract-status' + (s.overdue ? ' late' : '')}>{status}</span>
        </div>
        <div className="deal-numbers">
          <div><small>{tr('contract.date')}</small>{date(s.signed)}</div>
          <div><small>{tr('contract.duration')}</small>{tr('contract.months', { count: s.months })}</div>
          <div><small>{tr('contract.amount')}</small>{money(s.total)}</div>
          <div><small>{tr('contract.paid_initial')}</small>{money(s.initial_paid)}
            {s.initial_paid < s.initial && <small>{tr('contract.plan')} {money(s.initial)}</small>}</div>
          {!terminated && <div><small>{tr('contract.balance')}</small>{money(s.balance)}</div>}
          {s.overdue > 0 && <div className="late"><small>{tr('contract.days_late', { count: days })}</small>{money(s.overdue)}</div>}
        </div>
        <small>{tr('contract.created', { date: new Date(s.created_at).toLocaleString(locale, { timeZone: 'Europe/Moscow' }), author: actor(s.author) })}</small>
        {s.terminated_at && <p>{tr('contract.termination', { date: terminationDate(s.terminated_at), author: actor(s.terminated_by!) })}</p>}
      </section>
      </Page>
      <div className="deal-tabs" role="group" aria-label={tr('contract.tabs')}>
        <Page route="contract.tabs" data={{ contract: s, panel, select: setPanel }}>
          {panels.map(([label, Icon, tabId]) => (
            <Ui key={tabId} id={tabId} data={{ contract: s, panel, select: setPanel }}>
              <button aria-pressed={panel === label} onClick={() => setPanel(label)}>
                <Icon />{tr(tabId)}
              </button>
            </Ui>
          ))}
          {tabs.map(({ route, tab }) => (
            <button key={route} aria-pressed={panel === route} onClick={() => setPanel(route)}>{tab}</button>
          ))}
        </Page>
      </div>
      {custom && <Page route={custom.route} data={s} />}
      {issue && <p role="alert">{issue}</p>}
      {panel === ru['contract.tab.client'] && <>
        <ContractPerson id={s.person_id} name={s.customer} client locked={terminated} />
        <Related sale={s} />
      </>}
      {panel === ru['contract.tab.guarantors'] && (s.guarantors.length
        ? s.guarantors.map(g => <ContractPerson key={g.person_id} id={g.person_id} name={g.name} />)
        : <div className="card padded">{tr('contract.no_guarantors')}</div>)}
      <div hidden={panel !== ru['contract.tab.comments']}>
        <Comments subject="sales" id={s.id} />
      </div>
      {panel === ru['contract.tab.goods'] && <Page route="contract.goods" data={s}><Goods sale={s} /></Page>}
      <div hidden={panel !== ru['contract.tab.payments']}>
        <Page route="contract.payments" data={s}>
        <section className="card padded">
          <div className="line">
            <h2>{ru['contract.tab.payments']}</h2>
            <span>{tr('contract.advance')} {money(s.initial_paid)} {tr('contract.of')} {money(s.initial)}</span>
          </div>
          {!terminated && s.balance > 0 && can('sales.pay') && (
            <form onSubmit={pay}>
              <fieldset disabled={busy} className="deal-payment">
                {s.initial > s.initial_paid && <label>{tr('payment.field.purpose')}
                  <Ui key={key} id="payment.field.purpose">
                    <select name="purpose">
                      <option value="initial">{tr('payment.initial')} {money(s.initial - s.initial_paid)}</option>
                      {s.balance > s.initial - s.initial_paid && <option value="regular">{tr('payment.regular')}</option>}
                    </select>
                  </Ui>
                </label>}
                <Page route="payment.field.paid_on" data={s}>
                  <label>{tr('payment.field.paid_on')}
                    <DateInput name="paid_on" required min={s.signed} defaultValue={today()} />
                  </label>
                </Page>
                <Page route="payment.field.amount" data={s}>
                  <label>{tr('payment.field.amount')}<RublesInput name="amount" placeholder="0,00" /></label>
                </Page>
                <Page route="payment.field.method" data={s}><PaymentMethod key={key} sale={s} /></Page>
                <Page route="payment.fields" data={s} />
                <Page route="payment.field.note" data={s}>
                  <label>{tr('payment.field.note')}<input name="note" maxLength={1000} placeholder={tr('payment.optional')} /></label>
                </Page>
                <Ui id="payment.submit" data={s}><button className="primary">{tr('payment.submit')}</button></Ui>
              </fieldset>
            </form>
          )}
        </section>
        <PaymentTables sale={s} rows={rows} actor={actor} />
        </Page>
      </div>
    </div>
    </Page>
  )
}
