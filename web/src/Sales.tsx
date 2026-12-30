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
import { Wait, Title, Page } from './Parts'
import { ClientInfo, PersonSummary } from './ClientInfo'
import { ClientEditor, type Person } from './Clients'
import { useDraft, useDraftForm } from './drafts'
import { rubles } from './rubles'
import { RublesInput } from './RublesInput'
import { calculateDeposit, calculatePrice, emptyPrice, type Deposit, type Price, type Unit } from './pricing'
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
          <p role="alert">Нет прав на оформление рассрочки</p>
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
    <button className="party-remove" type="button" onClick={remove}
      title="Убрать поручителя" aria-label={'Убрать поручителя ' + person.full_name}><X /></button>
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
        <input
          aria-label={customer ? 'Поиск клиента' : 'Поиск поручителя'}
          placeholder="ФИО, телефон или почта"
          autoFocus={!!collapse}
          autoComplete="off"
          value={q}
          onChange={(e) => set(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') e.preventDefault()
          }}
        />
        {(q || collapse) && <button type="button" className="party-remove"
          aria-label={q ? 'Очистить поиск' : 'Закрыть поиск'}
          onClick={() => q ? set('') : collapse?.()}><X /></button>}
      </div>
      {q.trim() && <div className="sale-picker-results">
        {!more && options?.length === 0 && <small>Нет подходящих записей</small>}
        {options?.map((p) => (
          <div className="person-result" key={p.id}>
            <button type="button" className="person-pick" onClick={() => { pick(p); set('') }}>
              <PersonSummary person={p} />
            </button>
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
  const { can } = useWorkspace()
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
      fail('Выберите клиента из списка')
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
        throw Error('Для оформления договора с авансом нужно право регистрации оплат')
      if (!investor) throw Error('Выберите инвестора')
      if (total > 0 && draft.initial >= total)
        throw Error('Первоначальный взнос должен быть меньше стоимости товаров')
      const plan = await api<Plan & { guarantors: string[] }>(
        '/sales/preview',
        draft,
      )
      setReview({ draft, plan, key: crypto.randomUUID() })
      window.scrollTo(0, 0)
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
          <button type="button" className="back" onClick={returnToSale}>
            <ArrowLeft /> К рассрочке
          </button>
          {adding === 'guarantor' && people.length + fresh.length >= 20 ? (
            <Wait error="Можно добавить до 20 поручителей" />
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
            <Wait error={adding === 'guarantor' ? 'Нет прав для добавления поручителя' : 'Нет прав для добавления клиента'} />
          )}
        </div>
      )}
      <div hidden={!!adding} className={review ? undefined : 'sale-create'}>
        <div className="sale-heading">
          <a className="sale-return" href="#sales" aria-label="Все рассрочки" title="Все рассрочки">
            <ArrowLeft />
          </a>
          <Title actions={draft.notice}>
            {review ? 'Проверка рассрочки' : 'Новая рассрочка'}
            {numbering && <span title="Номер присваивается при сохранении"> №{numbering.current + 1}</span>}
          </Title>
        </div>
        <div hidden={!!review}>
          <form {...draft.formProps} onSubmit={preview}>
            <fieldset disabled={busy}>
              <section className="card padded sale-parties">
                <div className="sale-party">
                  <div className="line">
                    <h2>Клиент</h2>
                    {client ? <button className="party-link" type="button" onClick={() => select(null)}>
                      <ArrowLeftRight /> Заменить
                    </button> : can('people.manage') && (
                      <a
                        href={draftHash.replace('#sales/new', '#sales/new/client')}
                        onClick={() => setOpenedHere(true)}
                      >
                        <Plus /> Создать клиента
                      </a>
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
                    <h2>Поручители</h2>
                    {can('people.manage') && people.length + fresh.length < 20 && (
                      <a
                        href={draftHash.replace('#sales/new', '#sales/new/guarantor')}
                        onClick={() => setOpenedHere(true)}
                      >
                        <Plus /> Создать поручителя
                      </a>
                    )}
                  </div>
                  {people.map(p => <SelectedGuarantor key={p.id} person={p}
                    remove={() => setPeople(people.filter(v => v !== p))} />)}
                  {people.length + fresh.length < 20 && (
                    people.length && !finding ? (
                      <button type="button" className="party-link" onClick={() => findMore(true)}>
                        <Search /> Ещё поручитель
                      </button>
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
                    <h2 id="sale-investor-title">Инвестор</h2>
                  </div>
                  <div className="sale-investor-select">
                    <select aria-labelledby="sale-investor-title" required value={investor} onChange={e => choose(e.target.value)}>
                      <option value="" disabled>Выберите инвестора</option>
                      {options.data?.map(i => <option key={i.id} value={i.id}>{i.name}</option>)}
                    </select>
                    <ChevronDown aria-hidden="true" />
                  </div>
                  {options.error && <small role="alert">{options.error}</small>}
                </div>
                {fresh.map((i) => (
                  <div className="fields" key={i}>
                    <label>
                      Фамилия
                      <NameInput name="last_name" suffix={i} />
                    </label>
                    <label>
                      Имя
                      <NameInput name="first_name" suffix={i} />
                    </label>
                    <label>
                      Отчество
                      <NameInput name="middle_name" suffix={i} />
                    </label>
                    <label>
                      Телефон
                      <input type="tel" name={'phone' + i} required
                        onChange={event => {
                          const input = event.currentTarget
                          input.value = input.value.replace(/[^0-9+() -]/g, '').replace(/(?!^)\+/g, '')
                        }} />
                    </label>
                    <button
                      type="button"
                      onClick={() => add(fresh.filter((k) => k !== i))}
                    >
                      Убрать
                    </button>
                  </div>
                ))}
              </section>
              <section className="card padded">
                <div className="line">
                  <h2>Товары и цены</h2>
                  <div className="markup-unit" role="group" aria-label="Единица надбавки">
                    <button type="button" aria-pressed={unit === 'percent'}
                      onClick={() => setUnit('percent')}>%</button>
                    <button type="button" aria-pressed={unit === 'amount'}
                      onClick={() => setUnit('amount')}>₽</button>
                  </div>
                </div>
                {items.map(({ i, markup, sell }) => (
                  <div key={i} className="sale-item">
                    <label>
                      Товар
                      <input required name={'name' + i} />
                    </label>
                    <label>
                      Штук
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
                    </label>
                    <label>
                      Закупка, ₽/шт.
                      <RublesInput name={'buy' + i} value={prices[i]!.buy}
                        onEdit={buy => updatePrice(i, { buy })} />
                    </label>
                    <label>
                      Надбавка, {unit === 'percent' ? '%' : '₽/шт.'}
                      <RublesInput name={'markup' + i} value={markup} placeholder="0"
                        onEdit={value => updatePrice(i, { source: unit, value })} />
                    </label>
                    <label>
                      Цена, ₽/шт.
                      <RublesInput name={'sell' + i} value={sell}
                        onEdit={value => updatePrice(i, { source: 'sell', value })} />
                    </label>
                    {rows.length > 1 && (
                      <button
                        type="button"
                        aria-label="Убрать товар"
                        onClick={() => {
                          const next = { ...prices }
                          delete next[i]
                          setPrices(next)
                          setRows(rows.filter(r => r !== i))
                        }}
                      >
                        <X />
                      </button>
                    )}
                  </div>
                ))}
                <div className="sale-products-footer">
                  {rows.length < 100 && (
                    <button
                      type="button"
                      onClick={() => {
                        const id = Math.max(...rows) + 1
                        setPrices({ ...prices, [id]: emptyPrice })
                        setRows([...rows, id])
                      }}
                    >
                      <Plus />
                      Добавить товар
                    </button>
                  )}
                  <div className="sale-total">
                    <span>Итого за товары</span>
                    <b>{money(total)}</b>
                  </div>
                </div>
              </section>
              <section className="card padded">
                <h2>Рассрочка</h2>
                <div className="fields sale-terms">
                  <Page route="contract.field.signed" data={{ signed, total, value: signed, onEdit: sign }}>
                    <label>
                      Дата рассрочки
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
                      Первоначальный взнос, ₽
                      <RublesInput
                        name="initial"
                        value={initial.amount}
                        onEdit={value => setDeposit({ source: 'amount', value })}
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.initial_percent" data={{ signed, total, value: initial.percent, onEdit: (value: string) => setDeposit({ source: 'percent', value }) }}>
                    <label>
                      Первоначальный взнос, %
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
                      Начало выплат
                      <DateInput
                        key={signed}
                        min={signed ? new Date(Date.parse(signed) + 86400000).toISOString().slice(0, 10) : undefined}
                        defaultValue={nextMonth(signed || today())}
                        name="first"
                        required
                      />
                    </label>
                  </Page>
                  <Page route="contract.field.months" data={{ signed, total }}>
                    <label>
                      Срок в месяцах
                      <input
                        type="number" {...integerInput}
                        min="1"
                        max="120"
                        name="months"
                        defaultValue="12"
                        required
                      />
                    </label>
                  </Page>
                  <button className="primary">Рассчитать график <ChevronRight /></button>
                </div>
              </section>
              <Page route="contract.create.fields" data={{ signed, total }} />
            </fieldset>
          </form>
        </div>
        {review && (
          <>
            {review.plan.quote && <p role="status">Расширение изменило условия. Проверьте цены и график перед подтверждением.</p>}
            {client && <div className="line card padded">
              <PersonSummary person={client} />
              <ClientInfo person={client} />
            </div>}
            <Overview
              terms={review.plan.conditions ?? review.draft}
              plan={review.plan}
              names={review.plan.guarantors}
            />
            <p>Инвестор · {options.data?.find(i => i.id === review.draft.investor_id)?.name}.
              Из кассы спишется {money(review.draft.items.reduce((sum, i) => sum + i.buy * i.quantity, 0))} за товары.</p>
            <p>После подтверждения изменить условия рассрочки будет нельзя.</p>
            <div className="actions">
              <button
                disabled={busy}
                onClick={() => {
                  setReview(undefined)
                  fail('')
                  window.scrollTo(0, 0)
                }}
              >
                Изменить
              </button>
              <button disabled={busy} className="primary" onClick={confirm}>
                Подтвердить рассрочку
              </button>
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
          <h2>{p.customer}</h2>Рассрочка от {date(t.signed)}
        </div>
        {t.items.map((v, i) => (
          <div className="sale-line" key={i}>
            <span>
              {v.name}
              <small>
                {v.quantity} шт. × {money(v.sell)} · закупка по {money(v.buy)}
              </small>
            </span>
            <b>{money(v.quantity * v.sell)}</b>
          </div>
        ))}
        <div className="fields">
          <span>
            <small>Закупка</small>
            {money(p.cost)}
          </span>
          <span>
            <small>Наценка</small>
            {money(p.total - p.cost)}
          </span>
          <span>
            <small>Цена рассрочки</small>
            <b>{money(p.total)}</b>
          </span>
        </div>
        <p>Поручители — {names.join(', ') || 'нет'}</p>
      </section>
      <section className="card padded">
        <div className="line">
          <h2>График платежей</h2>
          {t.months} мес.
        </div>
        {p.lines.map((l) => (
          <div className="sale-line" key={l.num}>
            <span>
              {l.num ? '№ ' + l.num : 'Первоначальный взнос'} · {date(l.due)}
            </span>
            <b>{money(l.amount)}</b>
          </div>
        ))}
        <div className="sale-line">
          <b>Итого</b>
          <b>{money(p.total)}</b>
        </div>
      </section>
    </>
  )
}
const panels = [
  ['Клиент', UserRound], ['Платежи', Wallet], ['Товары', Package], ['Поручители', ShieldCheck], ['Комментарии', MessageSquareText],
] as const

function Details({ id, query }: { id: string; query: URLSearchParams }) {
  const { revision, reload, can, user, plugins, returnList } = useWorkspace()
  const tabs = plugins.flatMap(p => p.layers ?? []).filter(l => l.tab)
    .sort((a, b) => a.order - b.order || a.route.localeCompare(b.route))
  const [selected, setPanel] = useState(query.get('panel') === 'comments' ? 'Комментарии' : query.get('panel') === 'payments' ? 'Платежи' : 'Клиент')
  const custom = tabs.find(l => l.route === selected)
  const panel = custom || panels.some(([label]) => label === selected) ? selected : 'Клиент'
  const staff = useData<{items: {platform_user_id?: string; full_name: string}[]}>(
    can('employees.read') ? '/employees' : null, revision,
  )
  const path = '/sales/' + encodeURIComponent(id)
  const terminated = query.get('filter') === 'terminated'
  const { data: s, error } = useData<Contract>(path + '?limit=30' + (terminated ? '&filter=terminated' : ''), revision)
  const home = query.get('from') === 'overview'
  const returnTo = home ? '#overview' : returnList ? '#' + returnList : '#sales/list?' + query
  const backLabel = home ? 'На главную' : returnList?.startsWith('clients/') ? 'К карточке клиента' : returnList === 'investors' ? 'К финансам' : 'К списку рассрочек'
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
        throw Error('Введите сумму больше нуля и не больше остатка по выбранному назначению')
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
    || (id === user.user_id ? 'Вы' : 'Сотрудник')
  if (!s) return <><a className="back" href={returnTo}><ArrowLeft />{backLabel}</a><Wait error={error} /></>
  const rows = scheduleRows(s, today())
  const days = rows.find(row => row.days > 0)?.days ?? 0
  const status = terminated ? 'Расторгнут' : !s.balance ? 'Закрыт' : s.overdue ? 'Просрочен' : 'Активный'
  return (
    <Page route="contract" data={s}>
    <div className="deal">
      <a className="back" href={returnTo}><ArrowLeft />{backLabel}</a>
      <Title actions={<Page route="contract.actions" data={s}>{!terminated && <>
        <Favorite sale={s} updated={reload} />
        {can('sales.terminate') && (
          <button className="danger" disabled={busy} onClick={() => {
            setTerminationError('')
            termination.current?.showModal()
          }}>Расторгнуть договор</button>
        )}
      </>}</Page>}>Договор №{s.number}</Title>
      {!terminated && can('sales.terminate') && (
        <dialog ref={termination} key={id} className="termination" aria-labelledby="termination-title"
          aria-describedby="termination-effects" onCancel={e => { if (busy) e.preventDefault() }}>
          <div className="termination-heading">
            <FileX2 aria-hidden="true" />
            <div>
              <h2 id="termination-title">Расторгнуть договор №{s.number}?</h2>
              <small>{s.customer}</small>
            </div>
          </div>
          <div id="termination-effects">
            {s.balance > 0 && <p>Долг в размере <strong>{money(s.balance)}</strong> будет исключён из расчётов.</p>}
            <p>Все операции по договору останутся в кассе.</p>
            <strong>Отменить расторжение нельзя.</strong>
          </div>
          {terminationError && <p role="alert">{terminationError}</p>}
          <div className="termination-buttons">
            <button type="button" disabled={busy} onClick={() => termination.current?.close()}>Назад</button>
            <button className="danger" disabled={busy} onClick={terminate}>
              {busy ? 'Расторгаем…' : 'Расторгнуть договор'}
            </button>
          </div>
        </dialog>
      )}
      <Page route="contract.summary" data={s}>
      <section className="card padded deal-summary">
        <div className="line">
          <h2>{s.customer}</h2>
          <small>Инвестор · {s.investor_name}</small>
          {Object.entries(s.stages ?? {}).map(([module, stage]) =>
            <span className="contract-stage" key={module} title={module}>{stage.label}</span>)}
          <span className={'contract-status' + (s.overdue ? ' late' : '')}>{status}</span>
        </div>
        <div className="deal-numbers">
          <div><small>Дата договора</small>{date(s.signed)}</div>
          <div><small>Срок</small>{s.months} мес.</div>
          <div><small>Сумма</small>{money(s.total)}</div>
          <div><small>Внесено авансом</small>{money(s.initial_paid)}
            {s.initial_paid < s.initial && <small>План {money(s.initial)}</small>}</div>
          {!terminated && <div><small>Остаток</small>{money(s.balance)}</div>}
          {s.overdue > 0 && <div className="late"><small>Просрочка · {days} дн.</small>{money(s.overdue)}</div>}
        </div>
        <small>Создан {new Date(s.created_at).toLocaleString('ru-RU', { timeZone: 'Europe/Moscow' })} МСК · Оформил — {actor(s.author)}</small>
        {s.terminated_at && <p>Договор расторгнут {terminationDate(s.terminated_at)} · {actor(s.terminated_by!)}. Долг исключён из расчётов. Движения денег сохранены.</p>}
      </section>
      </Page>
      <div className="deal-tabs" role="group" aria-label="Разделы договора">
        <Page route="contract.tabs" data={{ contract: s, panel, select: setPanel }}>
          {panels.map(([label, Icon]) => (
            <button key={label} aria-pressed={panel === label} onClick={() => setPanel(label)}>
              <Icon />{label}
            </button>
          ))}
          {tabs.map(({ route, tab }) => (
            <button key={route} aria-pressed={panel === route} onClick={() => setPanel(route)}>{tab}</button>
          ))}
        </Page>
      </div>
      {custom && <Page route={custom.route} data={s} />}
      {issue && <p role="alert">{issue}</p>}
      {panel === 'Клиент' && <>
        <ContractPerson id={s.person_id} name={s.customer} client locked={terminated} />
        <Related sale={s} />
      </>}
      {panel === 'Поручители' && (s.guarantors.length
        ? s.guarantors.map(g => <ContractPerson key={g.person_id} id={g.person_id} name={g.name} />)
        : <div className="card padded">Поручителей нет</div>)}
      <div hidden={panel !== 'Комментарии'}>
        <Comments subject="sales" id={s.id} />
      </div>
      {panel === 'Товары' && <Page route="contract.goods" data={s}><Goods sale={s} /></Page>}
      <div hidden={panel !== 'Платежи'}>
        <Page route="contract.payments" data={s}>
        <section className="card padded">
          <div className="line">
            <h2>Платежи</h2>
            <span>Аванс {money(s.initial_paid)} из {money(s.initial)}</span>
          </div>
          {!terminated && s.balance > 0 && can('sales.pay') && (
            <form onSubmit={pay}>
              <fieldset disabled={busy} className="deal-payment">
                {s.initial > s.initial_paid && <label>Назначение
                  <select name="purpose" key={key}>
                    <option value="initial">Аванс · {money(s.initial - s.initial_paid)}</option>
                    {s.balance > s.initial - s.initial_paid && <option value="regular">По графику</option>}
                  </select>
                </label>}
                <Page route="payment.field.paid_on" data={s}>
                  <label>Дата оплаты
                    <DateInput name="paid_on" required min={s.signed} defaultValue={today()} />
                  </label>
                </Page>
                <Page route="payment.field.amount" data={s}>
                  <label>Сумма, ₽<RublesInput name="amount" placeholder="0,00" /></label>
                </Page>
                <Page route="payment.field.method" data={s}><PaymentMethod key={key} sale={s} /></Page>
                <Page route="payment.fields" data={s} />
                <Page route="payment.field.note" data={s}>
                  <label>Заметка<input name="note" maxLength={1000} placeholder="Необязательно" /></label>
                </Page>
                <button className="primary">Зарегистрировать оплату</button>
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
