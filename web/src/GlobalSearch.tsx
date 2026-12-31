import { tr } from './terms'
import { availableSearch, searchPage, type SearchProvider, type ResultItem } from './searchProviders'
import { Boundary, Ui } from './Parts'
import { useContext, useReducer, useEffect, useState } from 'react'
import { ChevronRight, Search, X } from 'lucide-react'
import { Commands, matchCommands } from './commands'
import { CommandButton } from './CommandCenter'
import { api, date, money } from './api'
import { useWorkspace } from './model'
import { useSavedSearch } from './useSavedSearch'
import { useInfiniteList, type ListPage } from './InfiniteList'
import { ClientInfo, PersonSummary } from './ClientInfo'
import type { Person } from './Clients'

const groups = {
  get clients() { return tr('search.clients') }, get contracts() { return tr('search.contracts') }, get payments() { return tr('search.payments') }, get guarantors() { return tr('search.guarantors') },
  get investors() { return tr('search.investors') }, get cash() { return tr('search.cash') }, get clientComments() { return tr('search.client_comments') },
  get contractComments() { return tr('search.contract_comments') }, get documents() { return tr('search.documents') },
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
    <span>{title}{info.archived && (" " + tr('search.archived'))}{info.text !== title && <small>{info.text}</small>}</span><ChevronRight />
  </a>
  const panel = kind === 'contractComments' ? 'comments' : 'payments'
  const href = kind === 'clientComments' ? '#clients/' + info.person :
    '#sales/' + (info.contract ?? target) + '?from=overview&panel=' + panel + (info.terminated ? '&filter=terminated' : '')
  const label = [info.number && '№' + info.number, info.day && date(info.day),
    info.reversed && tr('search.reversed'), info.terminated && tr('search.terminated'), info.text].filter(Boolean).join(' · ')
  if (kind === 'cash') return <details>
    <summary><span>{info.reversal && (tr('search.reversal') + " ")}{title}<small>{label}</small></span><b>{money(info.amount!)}</b><ChevronRight /></summary>
    <div>{info.accounts} · {info.author}
      {info.contract && can('sales.read') && <a href={href}>{tr('search.contract')}{info.number}<ChevronRight /></a>}
    </div>
  </details>
  const comment = kind === 'clientComments' || kind === 'contractComments'
  return <a href={href}>
    <span>{title}{comment && <small>{info.author} · {date(hit.stamp)}</small>}
      <small>{label}</small></span>
    {info.amount != null && <b>{money(info.amount)}</b>}<ChevronRight />
  </a>
}

type Count = { scope: string; key: string; total: number }
type Counts = { scope: string; totals: Record<string,number> }
function countResults(previous: Counts, { scope, key, total }: Count): Counts {
  return { scope, totals: { ...(previous.scope === scope ? previous.totals : {}), [key]: total } }
}

function ProviderResults({ provider, query, report, scope }: {
  provider: SearchProvider; query: string; scope: string; report: (count: Count) => void
}) {
  const { can, revision } = useWorkspace()
  const { data, more, error } = useInfiniteList<ListPage<ResultItem>>(query, revision,
    (batch, signal) => searchPage(provider, { ...batch, query, signal }, can), 24)
  const total = data?.total ?? (error ? -1 : undefined)
  useEffect(() => {
    if (total !== undefined) report({scope, key: provider.key, total})
  }, [total, provider.key, report, scope])
  if (!data?.items.length && !more) return null
  const View = provider.render
  const rows = data?.items.slice().sort((a,b) => (b.item.priority ?? 0) - (a.item.priority ?? 0))
  return <div>
    <h3>{provider.label}{data && ' · ' + data.total}</h3>
    {rows?.map(({ id, item, href }) => {
      const fallback = <span>{item.title ?? id}{item.subtitle && <small>{item.subtitle}</small>}</span>
      return <a key={id} href={href}>
        {View ? <Boundary fallback={fallback}><View item={item} query={query} /></Boundary> : fallback}
        <ChevronRight />
      </a>
    })}
    {more}
  </div>
}

export function GlobalSearch() {
  const { can, revision, plugins } = useWorkspace()
  const [text, change] = useSavedSearch('overview')
  const [query, set] = useState(text.trim())
  const [selected, filter] = useState('')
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
  const providers = availableSearch(plugins, can)
  const kind = selected === 'actions' || categories.some(k => k === selected) ||
    providers.some(p => p.key === selected) ? selected : ''
  const sources = providers.filter(p => !kind || kind === p.key)
  const scope = JSON.stringify([query, kind, sources.map(p => p.generation)])
  const [counts, report] = useReducer(countResults, { scope: '', totals: {} })
  const totals = counts.scope === scope ? Object.values(counts.totals) : []
  const complete = totals.length === sources.length && totals.every(n => n >= 0)
  const active = query && query === text.trim()
  const key = active && categories.length && (!kind || categories.some(k => k === kind)) ? JSON.stringify([query, kind]) : null
  const { data, more } = useInfiniteList<ListPage<Hit>>(key, revision, batch =>
    api('/sales/global-search?' + new URLSearchParams({ offset: String(batch.offset), limit: String(batch.limit) }),
      { search: query, kind }), 24)
  const { items } = useContext(Commands)
  const actions = active && (!kind || kind === 'actions') ? matchCommands(items, query) : []
  const total = actions.length + (data?.total ?? 0) + totals.reduce((sum,n) => sum + n, 0)
  const results = (positive: boolean) => sources.filter(p => ((p.priority ?? 0) > 0) === positive)
    .map(p => <ProviderResults key={p.key} query={query} provider={p} scope={scope} report={report} />)
  function clear() { change(''); filter('') }
  return <section className="card home-search">
    <div><Search /><Ui id="search.query"><input type="search" aria-label={tr('search.query')} placeholder={tr('search.placeholder')}
      maxLength={256} value={text} onChange={e => e.target.value ? change(e.target.value) : clear()}
      onKeyDown={e => { if (e.key === 'Escape') clear() }} /></Ui>
      {text && <Ui id="search.clear"><button aria-label={tr('search.clear')} onClick={clear}><X /></button></Ui>}
    </div>
    {text.trim() && <div className="search-scope">
      <Ui id="search.category">
        <select aria-label={tr('search.category')} value={kind} onChange={e => filter(e.target.value)}>
          <option value="">{tr('search.all')}</option>
          <option value="actions">{tr('search.actions')}</option>
          {categories.map(k => <option value={k} key={k}>{groups[k]}</option>)}
          {providers.map(p => <option key={p.key} value={p.key}>{p.label}</option>)}
        </select>
      </Ui>
      {active && complete && (data || !key) && <small>{tr('search.count')} {total}</small>}
    </div>}
    {active && <Ui key={scope} id="search.results"><div className="home-results">
      {results(true)}
      {!!actions.length && <><h3>{tr('search.actions')}</h3>{actions.map(a => <CommandButton key={a.id} item={a} />)}</>}
      {categories.map(k => {
        const rows = data?.items.filter(row => row.kind === k)
        return rows?.length ? <div key={k}><h3>{groups[k]}</h3>
          {rows.map(row => <Result key={row.id} hit={row} />)}
        </div> : null
      })}
      {more}
      {results(false)}
      {complete && !total && !more && <p>{tr('search.empty')}</p>}
    </div></Ui>}
  </section>
}
