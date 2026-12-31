import { ArrowLeft, Banknote, Clock3, FilePenLine, Wallet } from 'lucide-react'
import { money, useData } from './api'
import { Cash } from './Cash'
import { ContractHistory } from './Clients'
import { useWorkspace } from './model'
import { Page, Ui, Wait } from './Parts'
import { locale, tr } from './terms'
import './investor-report.css'

type Report = {
  name: string; company: boolean; archived: boolean; account: string; budget: string
  balance: number; capital: number; open_count: number; overdue: number; percent: number | null
  payout: number; withdrawn: number; investor_expected: number; investor_current: number
  company_expected: number; company_current: number; partners_expected: number | null; partners_current: number | null
}

export function InvestorReport({ id }: { id: string }) {
  const { revision, can } = useWorkspace()
  const { data: r, error } = useData<Report>('/sales/investors/' + encodeURIComponent(id) + '/report', revision)
  if (!r) return <><a className="back" href="#investors"><ArrowLeft />{tr('finance.title')}</a><Wait error={error} /></>
  const back = r.company ? '#investors' : '#investors?section=investors' + (r.archived ? '&archived=true' : '')
  const expected = r.company ? r.partners_expected ?? 0 : r.investor_expected
  const current = r.company ? r.partners_current ?? 0 : r.investor_current
  return <div className="finance-stack investor-report">
    <a className="back" href={back}><ArrowLeft />{tr('finance.title')}</a>
    <Page route="investor.report.content" data={r}>
      <header className="line">
        {!r.company && <strong>{r.percent == null ? tr('investor.no_share') : tr('report.share') + ' ' + r.percent.toLocaleString(locale) + '%'}</strong>}
      </header>
      <Ui id="investor.report.summary" data={r}>
        <section className="report-metrics">
          <div className="card"><small><Banknote />{tr('report.capital')}</small><b>{money(r.capital)}</b></div>
          <div className="card"><small><FilePenLine />{tr('report.active')}</small><b>{r.open_count}</b></div>
          <div className="card"><small><Wallet />{tr('report.cash')}</small><b>{money(r.balance)}</b></div>
          <div className="card"><small><Clock3 />{tr('report.late')}</small><b className={r.overdue ? 'report-late' : ''}>{money(r.overdue)}</b></div>
        </section>
      </Ui>
      <Ui id="investor.report.profit" data={r}>
        <section className="card padded finance-card">
          <table className="report-profit">
            <thead><tr><th>{tr('report.profit')}</th><th>{tr('report.expected')}</th><th>{tr('report.current')}</th></tr></thead>
            <tbody>
              <tr><th scope="row">{tr('report.own')}</th><td>{money(r.company_expected)}</td><td>{money(r.company_current)}</td></tr>
              <tr><th scope="row">{r.company ? tr('report.partners') : tr('report.person')}</th><td>{money(expected)}</td><td>{money(current)}</td></tr>
              <tr><th scope="row">{tr('report.total')}</th><td>{money(expected + r.company_expected)}</td><td>{money(current + r.company_current)}</td></tr>
            </tbody>
          </table>
        </section>
      </Ui>
      {can('sales.read') && <ContractHistory investor id={id} />}
      {can('sales.cash') && <Page route="cash" data={{ investor: id }}>
        <Cash investor={id} account={r.account} budget={r.budget} archived={r.archived} />
      </Page>}
    </Page>
  </div>
}
