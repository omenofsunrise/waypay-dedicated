import { useContextMenu } from './useContextMenu'
import { tr } from './terms'
import { usePagedApi, type ListPage } from './InfiniteList'
import { RefreshCw, Blocks, Settings2, UsersRound } from 'lucide-react'
import { useWorkspace, type Staff } from './model'
import { Ui, Page, Title, Wait, Empty, Status } from './Parts'

export function Employees() {
  const menu = useContextMenu('employee')
  const { revision, can, open } = useWorkspace()
  const { data, more } = usePagedApi<ListPage<Staff>>('/employees', revision)
  return (
    <>
      <Title>{tr('staff.title')}</Title>
      {data ? (
        <Page route="employees" data={data}>
          <section className="card staff">
            {data.items.length > 0 && (
              <Ui id="employees.table">
                <table aria-label={tr('staff.table')}>
                  <thead>
                    <tr>
                      <th>{tr('staff.employee')}</th>
                      <th>{tr('staff.department')}</th>
                      <th>{tr('staff.roles')}</th>
                      <th>{tr('staff.access')}</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {data.items.map((x) => {
                      const actions = menu(x, x.full_name)
                      return <tr key={x.membership_id} onContextMenu={actions.context}>
                        <td className="strong">
                          {x.full_name}
                          <small>{x.position}</small>
                        </td>
                        <td data-label={tr('staff.department')}>{x.department || '—'}</td>
                        <td data-label={tr('staff.roles')}>{x.roles?.join(', ') || '—'}</td>
                        <td data-label={tr('staff.access')}>
                          <Status active={x.active} value={x.active ? tr('staff.active') : tr('staff.blocked')} />
                        </td>
                        <td>
                          {can('employees.manage') && (
                            <Ui id="employee.access" data={x}>
                              <button
                                onClick={() => open({ kind: 'staff', employee: x })}
                              >
                                {x.active ? tr('staff.block') : tr('staff.unblock')}
                              </button>
                            </Ui>
                          )}
                          {actions.button}
                        </td>
                      </tr>
                    })}
                  </tbody>
                </table>
              </Ui>
            )}
            {!data.items.length && (
              <Empty>
                <UsersRound />
                <h2>{tr('staff.empty')}</h2>
              </Empty>
            )}
            {more}
          </section>
        </Page>
      ) : (
        more
      )}
    </>
  )
}
export function Plugins({ error }: { error?: string }) {
  const { plugins, can, open, refreshPlugins } = useWorkspace()
  return (
    <>
      <Title
        actions={
          <Ui id="plugins.refresh">
            <button onClick={refreshPlugins}>
              <RefreshCw />
              {tr('plugins.refresh')}
            </button>
          </Ui>
        }
      >
        {tr('plugins.title')}
      </Title>
      {error && <Wait error={error} />}
      {plugins.map((p) => (
        <article key={p.plugin.id} className="card padded">
          <div className="line">
            <h2 className="identity">
              <Blocks />
              {p.plugin.ui.title} <small>v{p.plugin.version}</small>
            </h2>
            <div className="actions">
              <span
                className={'status ' + (p.plugin.enabled ? 'active' : 'closed')}
              >
                {p.plugin.enabled ? tr('plugins.enabled') : tr('plugins.disabled')}
              </span>
              {can('extensions.manage') && (
                <Ui id="plugins.configure">
                  <button onClick={() => open({ kind: 'plugin', plugin: p })}>
                    <Settings2 />
                    {tr('plugins.configure')}
                  </button>
                </Ui>
              )}
            </div>
          </div>
          {p.error && <p role="alert">{p.error}</p>}
          {p.plugin.hooks?.map((h) => (
            <p key={h.point}>
              <small>
                {h.point} {tr('plugins.order')} {h.order}
              </small>
            </p>
          ))}
          {p.layers?.map((l) => (
            <small key={l.route + l.mode + (l.entry ?? '')}>
              {tr('plugins.page')}{l.route}» ·{' '}
              {
                {
                  replace: tr('plugins.replace'),
                  before: tr('plugins.before'),
                  after: tr('plugins.after'),
                  wrap: tr('plugins.wrap'),
                }[l.mode]
              }
            </small>
          ))}
        </article>
      ))}
      {!plugins.length && !error && (
        <section className="card">
          <Empty>
            <Blocks />
            <h2>{tr('plugins.empty')}</h2>
          </Empty>
        </section>
      )}
    </>
  )
}
