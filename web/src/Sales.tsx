import { numberingPath, type Numbering } from './Settings'
import { DateInput } from './DateInput'
import { useRef, useState, type FormEvent } from 'react'
import { ArrowLeft, Plus, X, ChevronRight } from 'lucide-react'
import { api, date, money, useData, message, field } from './api'
import { useWorkspace } from './model'
import { Wait, Title } from './Parts'
import { formatPhone } from './client-input'
import { ClientEditor } from './Clients'
import { useDraft, useDraftForm } from './drafts'
import { acceptsAmount, editRubles } from './rubles'
import { calculateDeposit, calculatePrice, emptyPrice, type Deposit, type Price, type Unit } from './pricing'
import './sales.css'

type Person = {
  id: string
  client_id: string | null
  full_name: string
  contacts: { kind: string; value: string }[]
}
type Item = { name: string; quantity: number; buy: number; sell: number }
type Terms = {
  signed: string
  months: number
  first: string
  initial: number
  items: Item[]
}
type Draft = Terms & {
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
  customer: string
  cost: number
  total: number
  lines: { num: number; amount: number; due: string }[]
}
type Summary = {
  id: string
  number: number
  customer: string
  signed: string
  goods: string
  total: number
  paid: number
  balance: number
  created_at: string
}
type Contract = Summary &
  Plan &
  Terms & {
    payments: { paid_on: string; amount: number; author: string; recorded_at: string }[]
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
const back = (
  <a className="back" href="#sales">
    <ArrowLeft />
    Все рассрочки
  </a>
)
export function Sales({ path }: { path: string }) {
  const { can } = useWorkspace()
  const [page, params] = path.split('?')
  const q = new URLSearchParams(params)
  const create = can('sales.create') && can('people.read')
  return (
    <div className="sales">
      {page === 'new' || page === 'new/client' ? (
        create ? (
          <NewSale
            key={params}
            person={q.get('person')}
            adding={page === 'new/client'}
            draftHash={'#sales/new' + (params ? '?' + params : '')}
          />
        ) : (
          <p role="alert">Нет прав на оформление рассрочки</p>
        )
      ) : page && page !== 'list' ? (
        <Details key={page} id={page} />
      ) : (
        <Register key={path} client={q.get('client') || ''} create={create} />
      )}
    </div>
  )
}
function Register({ client, create }: { client: string; create: boolean }) {
  const { revision } = useWorkspace()
  const [search, setSearch] = useState(''),
    [offset, setOffset] = useState(0)
  const { data, error } = useData<{ items: Summary[]; total: number }>(
    '/sales?' + new URLSearchParams({ client, search, offset: String(offset) }),
    revision,
  )
  return (
    <>
      {client && back}
      <Title
        actions={
          create && (
            <a className="primary" href="#sales/new">
              <Plus />
              Новая рассрочка
            </a>
          )
        }
      >
        {client ? 'Рассрочки клиента' : 'Рассрочки'}
      </Title>
      <div className="card">
        <div className="padded">
          <input
            type="search"
            aria-label="Поиск рассрочек"
            placeholder="Клиент, товар или номер рассрочки"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value)
              setOffset(0)
            }}
          />
        </div>
        {!data ? (
          <Wait error={error} />
        ) : !data.total ? (
          <div className="empty">
            {search ? 'Ничего не найдено' : 'Рассрочек пока нет'}
          </div>
        ) : (
          <>
            {data.items.map((s) => (
              <a className="sale-row" href={'#sales/' + s.id} key={s.id}>
                <span>
                  № {s.number}
                  <small>{date(s.signed)}</small>
                </span>
                <span>
                  <b>{s.customer}</b>
                  <small>{s.goods}</small>
                </span>
                <span>
                  <b>{money(s.total)}</b>
                  <small>
                    {s.balance ? 'Долг ' + money(s.balance) : 'Погашено'}
                  </small>
                </span>
                <ChevronRight />
              </a>
            ))}
            {data.total > 30 && (
              <div className="line padded">
                <button
                  disabled={!offset}
                  onClick={() => setOffset(offset - 30)}
                >
                  Назад
                </button>
                {offset + 1}–{offset + data.items.length} из {data.total}
                <button
                  disabled={offset + 30 >= data.total}
                  onClick={() => setOffset(offset + 30)}
                >
                  Далее
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </>
  )
}
function Picker({
  customer = false,
  exclude,
  pick,
}: {
  customer?: boolean
  exclude: string[]
  pick: (p: Person) => void
}) {
  const [q, set] = useState('')
  const { data, error } = useData<{ items: Person[] }>(
    q.trim()
      ? (customer ? '/clients?status=active&' : '/people?') +
          'limit=10&search=' +
          encodeURIComponent(q.trim())
      : null,
  )
  const options = data?.items.filter((p) => !exclude.includes(p.id))
  return (
    <div className="sale-picker">
      <input
        aria-label={customer ? 'Поиск клиента' : 'Поиск поручителя'}
        placeholder="Фамилия или телефон"
        value={q}
        onChange={(e) => set(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') e.preventDefault()
        }}
      />
      {error && <p role="alert">{error}</p>}
      {options?.length === 0 && <small>Нет подходящих записей</small>}
      {options?.map((p) => (
        <button
          type="button"
          key={p.id}
          onClick={() => {
            pick(p)
            set('')
          }}
        >
          {p.full_name}{' '}
          <small>
            {formatPhone(
              p.contacts.find((c) => c.kind === 'phone')?.value || '',
            )}
          </small>
        </button>
      ))}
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

function RublesInput({ onEdit, ...props }: {
  id?: string
  name: string
  defaultValue?: string
  placeholder?: string
  value?: string
  onEdit?: (value: string) => void
}) {
  const previous = useRef('')
  return (
    <input
      {...props}
      required
      inputMode="decimal"
      data-price={onEdit ? '' : undefined}
      pattern={onEdit ? '-?[0-9 ]+([.,][0-9]{1,2})?' : undefined}
      title={onEdit ? 'Введите число с точностью до двух знаков после запятой' : undefined}
      onFocus={event => { previous.current = event.currentTarget.value }}
      onBeforeInput={event => {
        if (!acceptsAmount(event.currentTarget, event.data) || /\s/.test(event.data))
          event.preventDefault()
      }}
      onPaste={event => {
        if (!acceptsAmount(event.currentTarget, event.clipboardData.getData('text')))
          event.preventDefault()
      }}
      onDrop={event => event.preventDefault()}
      onChange={(event) => {
        editRubles(event.currentTarget, props.value ?? previous.current)
        previous.current = event.currentTarget.value
        onEdit?.(event.currentTarget.value)
      }}
      onKeyDown={(event) => {
        const input = event.currentTarget
        const pos = input.selectionStart
        if (pos === null || pos !== input.selectionEnd) return
        // Skip the separator so deletion removes a digit on the first press.
        if (event.key === 'Backspace' && input.value[pos - 1] === ' ')
          input.setSelectionRange(pos - 1, pos - 1)
        if (event.key === 'Delete' && input.value[pos] === ' ')
          input.setSelectionRange(pos + 1, pos + 1)
      }}
    />
  )
}

function rubles(value: string) {
  const [whole, fraction = ''] = value.replace(/\s/g, '').split(/[.,]/)
  if (!whole || !/^\d+([,.]\d{1,2})?$/.test(value.replace(/\s/g, '')))
    throw Error('Введите сумму в рублях, например 1250,50')
  return Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
}
type SaleProps = {
  person: string | null
  adding: boolean
  draftHash: string
}

type SaleState = {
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
  const [fresh, add] = useState<number[]>(saved?.fresh ?? [])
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
    rows, fresh, signed, prices, unit, deposit,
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
        first: field(d, 'first'),
        items: rows.map((i) => ({
          name: field(d, 'name' + i),
          quantity: Number(field(d, 'quantity' + i)),
          buy: rubles(field(d, 'buy' + i)),
          sell: rubles(field(d, 'sell' + i)),
        })),
      }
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
        { ...review.draft, lines: review.plan.lines },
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
          {can('people.manage') ? (
            <ClientEditor
              notifyRestore={!openedHere}
              cancel={returnToSale}
              onCreated={(id) => {
                setPersonId(id)
                select(undefined)
                fail('')
                returnToSale()
              }}
            />
          ) : (
            <Wait error="Нет прав для добавления клиента" />
          )}
        </div>
      )}
      <div hidden={adding}>
        {back}
        <Title actions={draft.notice}>
          {review ? 'Проверка рассрочки' : 'Новая рассрочка'}
          {numbering && <span title="Номер присваивается при сохранении"> №{numbering.current + 1}</span>}
        </Title>
        <div hidden={!!review}>
          <form {...draft.formProps} onSubmit={preview}>
            <fieldset disabled={busy}>
              <section className="card padded sale-parties">
                <div className="sale-party">
                  <div className="line">
                    <h2>Клиент</h2>
                    {!client && can('people.manage') && (
                      <a
                        href={draftHash.replace('#sales/new', '#sales/new/client')}
                        onClick={() => setOpenedHere(true)}
                      >
                        Добавить клиента
                      </a>
                    )}
                  </div>
                  {client ? (
                    <div className="line">
                      <b>{client.full_name}</b>
                      <button type="button" onClick={() => select(null)}>
                        Изменить
                      </button>
                    </div>
                  ) : (
                    <Picker
                      customer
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
                      <button
                        type="button"
                        className="sale-add"
                        onClick={() => add([...fresh, Math.max(0, ...fresh) + 1])}
                      >
                        <Plus size={16} /> Новый поручитель
                      </button>
                    )}
                  </div>
                  {people.length + fresh.length < 20 && (
                    <Picker
                      exclude={[client?.id || '', ...people.map((p) => p.id)]}
                      pick={(p) => setPeople([...people, p])}
                    />
                  )}
                  {people.map((p) => (
                    <div className="line" key={p.id}>
                      {p.full_name}
                      <button
                        type="button"
                        onClick={() => setPeople(people.filter((v) => v !== p))}
                      >
                        Убрать
                      </button>
                    </div>
                  ))}
                </div>
                {fresh.map((i) => (
                  <div className="fields" key={i}>
                    <label>
                      Фамилия
                      <input name={'last_name' + i} required />
                    </label>
                    <label>
                      Имя
                      <input name={'first_name' + i} required />
                    </label>
                    <label>
                      Отчество
                      <input name={'middle_name' + i} />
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
                <div className="sale-line">
                  <span>Итого за товары</span>
                  <b>{money(total)}</b>
                </div>
              </section>
              <section className="card padded">
                <h2>Рассрочка</h2>
                <div className="fields sale-terms">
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
                  <label>
                    Первоначальный взнос, ₽
                    <RublesInput
                      name="initial"
                      value={initial.amount}
                      onEdit={value => setDeposit({ source: 'amount', value })}
                    />
                  </label>
                  <label className="deposit-percent">
                    Первоначальный взнос, %
                    <RublesInput
                      name="initial_percent"
                      value={initial.percent}
                      placeholder="0"
                      onEdit={value => setDeposit({ source: 'percent', value })}
                    />
                  </label>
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
                </div>
              </section>
              <button className="primary">Рассчитать график</button>
            </fieldset>
          </form>
        </div>
        {review && (
          <>
            <Overview
              terms={review.draft}
              plan={review.plan}
              names={review.plan.guarantors}
            />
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
        {t.initial > 0 && <small>Первоначальный взнос нужно зарегистрировать отдельно при получении денег.</small>}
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
function Details({ id }: { id: string }) {
  const { revision, reload, can, user } = useWorkspace()
  const path = '/sales/' + encodeURIComponent(id)
  const { data: s, error } = useData<Contract>(path, revision)
  const [issue, fail] = useState(''),
    [busy, set] = useState(false)
  const [key, setKey] = useState(() => crypto.randomUUID())
  async function pay(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!s || busy) return
    const form = e.currentTarget
    const d = new FormData(form)
    set(true)
    fail('')
    try {
      const amount = rubles(field(d, 'amount'))
      if (amount <= 0 || amount > s.balance)
        throw Error('Введите сумму больше нуля и не больше остатка долга')
      await api(path + '/payments', { amount, paid_on: field(d, 'paid_on') }, 'POST', key)
      form.reset()
      setKey(crypto.randomUUID())
      reload()
    } catch (e) {
      fail(message(e))
    } finally {
      set(false)
    }
  }
  const actor = (id: string) => (id === user.user_id ? 'вы' : id)
  return (
    <>
      {back}
      {!s ? (
        <Wait error={error} />
      ) : (
        <>
          <Title>Рассрочка № {s.number}</Title>
          <section className="card padded">
            <h2>{s.customer} · от {date(s.signed)}</h2>
            <small>
              Договор создан {new Date(s.created_at).toLocaleString('ru-RU', {
                timeZone: 'Europe/Moscow',
              })} МСК · Оформил — {actor(s.author)}
            </small>
            <div className="sale-line">
              <span>Оплачено {money(s.paid)} из {money(s.total)}</span>
              <b>{s.balance ? 'Остаток долга ' + money(s.balance) : 'Погашено'}</b>
            </div>
            {s.balance > 0 && can('sales.pay') && (
              <form onSubmit={pay}>
                <fieldset disabled={busy}>
                  <div className="fields">
                    <label>
                      Дата оплаты
                      <DateInput name="paid_on" required min={s.signed}
                        max={today()} defaultValue={today()} />
                    </label>
                    <label>
                      Сумма, ₽
                      <RublesInput name="amount" placeholder="0,00" />
                    </label>
                  </div>
                  <button className="primary">Зарегистрировать оплату</button>
                </fieldset>
                {issue && <p role="alert">{issue}</p>}
              </form>
            )}
            <h3>История оплат</h3>
            {!s.payments.length && <span>Оплат пока нет</span>}
            {s.payments.map((payment) => (
              <div className="sale-line" key={payment.recorded_at}>
                <span>
                  {date(payment.paid_on)}
                  <small> · Внёс запись — {actor(payment.author)}</small>
                </span>
                <b>{money(payment.amount)}</b>
              </div>
            ))}
          </section>
          <Overview
            terms={s}
            plan={s}
            names={s.guarantors.map((g) => g.name)}
          />
        </>
      )}
    </>
  )
}
