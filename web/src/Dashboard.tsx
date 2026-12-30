import { GlobalSearch } from './GlobalSearch'
import { ArrowDownLeft, ArrowUpRight, CalendarDays, ChevronRight, Clock3, FilePenLine, Wallet, type LucideIcon } from 'lucide-react'
import { money, useData } from './api'
import { useWorkspace } from './model'
import { usePagedApi, type ListPage } from './InfiniteList'
import './dashboard.css'

type Link = { id: string; title: string }
type Sale = { id: string; number: number; customer: string }
type Due = Sale & { amount: number }
type Latest = Sale & { created_at: string; terminated_at: string | null; total: number; goods: string }
const saleLink = (id: string, terminated = false) =>
  '#sales/' + id + '?from=overview&panel=payments' + (terminated ? '&filter=terminated' : '')

function Metric({ icon: Icon, label, amount, hint, tone = '' }: {
  icon: LucideIcon; label: string; amount: number; hint: string; tone?: string
}) {
  return <div className={'home-metric ' + tone} title={hint}>
    <span><Icon />{label}</span><strong>{money(amount)}</strong>
  </div>
}

export function Dashboard({ sections }: { sections: Link[] }) {
  const { can, revision } = useWorkspace()
  const sales = can('sales.read')
  const home = useData<{ balance: number; overdue: number; latest: Latest | null }>(sales ? '/sales/overview' : null, revision)
  const cash = useData<{ available: number; income: number; expense: number }>(can('sales.cash') ? '/sales/overview-cash' : null, revision)
  const due = usePagedApi<ListPage<Due> & { amount: number }>(sales ? '/sales/due-today' : null, revision)
  const last = home.data?.latest
  return <div className="dashboard">
    <GlobalSearch sections={sections} />
    {(home.error || cash.error) && <p role="alert">{home.error || cash.error}</p>}
    {(home.data || cash.data) && <section className="card home-metrics" aria-label="Финансовая сводка">
      {cash.data && <Metric icon={Wallet} label="Лимит выдачи" amount={cash.data.available} hint="Максимальный остаток одной доступной кассы" />}
      {home.data && <>
        <Metric icon={FilePenLine} label="Остаток по рассрочкам" amount={home.data.balance} hint="Осталось выплатить по действующим договорам, включая просрочку" />
        <Metric icon={Clock3} label="Просрочка" amount={home.data.overdue} tone={home.data.overdue ? 'late' : ''} hint="Из остатка по рассрочкам" />
      </>}
      {cash.data && <>
        <Metric icon={ArrowDownLeft} label="Доход за месяц" amount={cash.data.income} tone="positive" hint="Внешние поступления с начала месяца, включая вклады инвесторов" />
        <Metric icon={ArrowUpRight} label="Расход за месяц" amount={cash.data.expense} hint="Списания с начала месяца без внутренних переводов" />
      </>}
    </section>}
    {due.data?.total ? <section className="card home-block">
      <div className="line"><h2><CalendarDays />Платежи сегодня · {due.data.total}</h2><strong>{money(due.data.amount)}</strong></div>
      <div className="home-due">{due.data.items.map(d => <a key={d.id} href={saleLink(d.id)}>
        <span>{d.customer}<small>Договор №{d.number}</small></span><b>{money(d.amount)}</b><ChevronRight />
      </a>)}{due.more}</div>
    </section> : due.more}
    {last && <section className="card home-block">
      <h2><FilePenLine />Ваша последняя рассрочка</h2>
      <a href={saleLink(last.id, !!last.terminated_at)}>
        <span>{last.customer}<small>№{last.number} · {new Date(last.created_at).toLocaleString('ru-RU', {
          timeZone: 'Europe/Moscow', dateStyle: 'short', timeStyle: 'short',
        })} МСК · {last.goods}{last.terminated_at && ' · Расторгнут'}</small></span>
        <b>{money(last.total)}</b><ChevronRight />
      </a>
    </section>}
  </div>
}
