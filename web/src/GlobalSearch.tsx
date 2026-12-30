import { useEffect, useState } from 'react'
import { ChevronRight, Search, X } from 'lucide-react'
import { cashActions } from './financeActions'
import { api, date, money } from './api'
import { useWorkspace } from './model'
import { useSavedSearch } from './useSavedSearch'
import { useInfiniteList, type ListPage } from './InfiniteList'
import { ClientInfo, PersonSummary } from './ClientInfo'
import type { Person } from './Clients'

const groups = {
  clients: 'Клиенты', contracts: 'Рассрочки', payments: 'Платежи', guarantors: 'Поручители',
  investors: 'Инвесторы', cash: 'Кассовые операции', clientComments: 'Комментарии клиентов',
  contractComments: 'Комментарии к договорам', documents: 'Паспорта',
}
type Kind = keyof typeof groups
type Hit = {
  id: string; kind: Kind; title: string; target: string; stamp: string
  info: Partial<Person> & {
    person?: string; text?: string; day?: string; amount?: number; contract?: string
    number?: number; terminated?: boolean; accounts?: string; author?: string
    reversed?: boolean; reversal?: boolean
  }
}
const normalize = (s: string) => s.toLowerCase().replaceAll('ё', 'е').trim()

function Result({ hit }: { hit: Hit }) {
  const { kind, info, target, title } = hit
  const { can } = useWorkspace()
  const person = {
    id: info.person ?? target, full_name: title, contacts: info.contacts ?? [],
    birth_date: info.birth_date ?? null, client: info.client ?? null,
  }
  if (kind === 'clients') return <a href={'#clients/' + target}><PersonSummary person={person} /><ChevronRight /></a>
  if (kind === 'guarantors' || kind === 'documents') return <div className="search-person">
    <div><PersonSummary person={person} />{kind === 'documents' && <small>{info.text}</small>}</div>
    <ClientInfo person={person} customer={kind === 'documents'} />
  </div>
  if (kind === 'investors') return <a href={'#investors?id=' + target + '&archived=' + Boolean(info.archived)}>
    <span>{title}{info.archived && ' · Архив'}{info.text !== title && <small>{info.text}</small>}</span><ChevronRight />
  </a>
  const panel = kind === 'contractComments' ? 'comments' : 'payments'
  const href = kind === 'clientComments' ? '#clients/' + info.person :
    '#sales/' + (info.contract ?? target) + '?from=overview&panel=' + panel + (info.terminated ? '&filter=terminated' : '')
  const label = [info.number && '№' + info.number, info.day && date(info.day),
    info.reversed && 'Отменено', info.terminated && 'Расторгнут', info.text].filter(Boolean).join(' · ')
  if (kind === 'cash') return <details>
    <summary><span>{info.reversal && 'Отмена · '}{title}<small>{label}</small></span><b>{money(info.amount!)}</b><ChevronRight /></summary>
    <div>{info.accounts} · {info.author}
      {info.contract && can('sales.read') && <a href={href}>Открыть договор №{info.number}<ChevronRight /></a>}
    </div>
  </details>
  const comment = kind === 'clientComments' || kind === 'contractComments'
  return <a href={href}>
    <span>{title}{comment && <small>{info.author} · {date(hit.stamp)}</small>}
      <small>{label}</small></span>
    {info.amount != null && <b>{money(info.amount)}</b>}<ChevronRight />
  </a>
}

export function GlobalSearch({ sections }: { sections: { id: string; title: string }[] }) {
  const { can, revision } = useWorkspace()
  const [text, change] = useSavedSearch('overview')
  const [query, set] = useState(text.trim())
  const [kind, filter] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => set(text.trim()), 220)
    return () => clearTimeout(timer)
  }, [text])
  const people = can('people.read')
  const sales = can('sales.read')
  const allowed: Record<Kind, boolean> = {
    clients: people, contracts: sales, payments: sales, guarantors: people,
    investors: can('sales.investors'), cash: can('sales.cash'), clientComments: people,
    contractComments: sales, documents: people && can('documents.read'),
  }
  const categories = (Object.keys(groups) as Kind[]).filter(k => allowed[k])
  const active = query && query === text.trim()
  const key = active && categories.length && kind !== 'actions' ? JSON.stringify([query, kind]) : null
  const { data, more } = useInfiniteList<ListPage<Hit>>(key, revision, batch =>
    api('/sales/global-search?' + new URLSearchParams({ offset: String(batch.offset), limit: String(batch.limit) }),
      { search: query, kind }), 24)
  const commands: { id: string; title: string; aliases?: string }[] = [
    ...sections.map(a => ({ ...a, aliases: a.id === 'sales/new' ? 'оформить договор создать рассрочку' : '' })),
    { id: 'settings/plugins', title: 'Расширения' },
  ]
  if (people && can('people.manage')) commands.push(
    { id: 'clients/new', title: 'Новый клиент', aliases: 'добавить клиента создать клиента' })
  if (sales) commands.push(
    { id: 'sales/list?filter=overdue', title: 'Просроченные платежи' },
    { id: 'sales/list?filter=mine', title: 'Мои рассрочки' },
    { id: 'sales/list?favorite=true', title: 'Избранные рассрочки' },
    { id: 'sales/list?filter=archive', title: 'Архив рассрочек' },
    { id: 'sales/list?filter=terminated', title: 'Расторгнутые договоры' })
  if (allowed.investors) {
    commands.push(
      { id: 'investors?section=investors', title: 'Список инвесторов' },
      { id: 'investors?action=share', title: 'Изменить долю инвестора', aliases: 'поменять процент прибыли' })
    if (people && can('people.manage')) commands.push(
      { id: 'investors?action=new', title: 'Добавить инвестора', aliases: 'создать новый инвестор' })
    if (allowed.cash) {
      commands.push({ id: 'investors?section=budget', title: 'Бюджет компании' })
      for (const [code, title, aliases] of cashActions) commands.push({ id: 'investors?action=' + code, title, aliases })
    }
  }
  const words = normalize(query).split(/\s+/)
  const actions = commands.filter(a => {
    const terms = normalize(a.title + ' ' + (a.aliases ?? ''))
    return (!kind || kind === 'actions') && words.every(word => terms.includes(word))
  }).sort((a, b) => Number(normalize(b.title).startsWith(normalize(query))) - Number(normalize(a.title).startsWith(normalize(query))))
  function clear() { change(''); filter('') }
  return <section className="card home-search">
    <div><Search /><input type="search" aria-label="Глобальный поиск" placeholder="Поиск по всем разделам"
      maxLength={256} value={text} onChange={e => e.target.value ? change(e.target.value) : clear()}
      onKeyDown={e => { if (e.key === 'Escape') clear() }} />
      {text && <button aria-label="Очистить поиск" onClick={clear}><X /></button>}
    </div>
    {text.trim() && <div className="search-scope">
      <select aria-label="Область поиска" value={kind} onChange={e => filter(e.target.value)}>
        <option value="">Все категории</option>
        <option value="actions">Действия</option>
        {categories.map(k => <option value={k} key={k}>{groups[k]}</option>)}
      </select>
      {active && (data || !key) && <small>Найдено · {(data?.total ?? 0) + actions.length}</small>}
    </div>}
    {active && <div className="home-results" key={key ?? kind}>
      {!!actions.length && <><h3>Действия</h3>{actions.map(a => <a key={a.id} href={'#' + a.id}>{a.title}<ChevronRight /></a>)}</>}
      {categories.map(k => {
        const rows = data?.items.filter(row => row.kind === k)
        return rows?.length ? <div key={k}><h3>{groups[k]}</h3>
          {rows.map(row => <Result key={row.id} hit={row} />)}
        </div> : null
      })}
      {more}
      {!actions.length && !data?.total && !more && <p>Ничего не найдено</p>}
    </div>}
  </section>
}
