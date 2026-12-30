import { usePagedApi, type ListPage } from './InfiniteList'
import { RefreshCw, Blocks, Settings2, UsersRound } from 'lucide-react'
import { useWorkspace, type Staff } from './model'
import { Page, Title, Wait, Empty, Status } from './Parts'

export function Employees() {
  const { revision, can, open } = useWorkspace()
  const { data, more } = usePagedApi<ListPage<Staff>>('/employees', revision)
  return (
    <>
      <Title>Сотрудники</Title>
      {data ? (
        <Page route="employees" data={data}>
          <section className="card staff">
            {data.items.length > 0 && (
              <table aria-label="Список сотрудников">
                <thead>
                  <tr>
                    <th>Сотрудник</th>
                    <th>Отдел</th>
                    <th>Роли</th>
                    <th>Доступ</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {data.items.map((x) => (
                    <tr key={x.membership_id}>
                      <td className="strong">
                        {x.full_name}
                        <small>{x.position}</small>
                      </td>
                      <td data-label="Отдел">{x.department || '—'}</td>
                      <td data-label="Роли">{x.roles?.join(', ') || '—'}</td>
                      <td data-label="Доступ">
                        <Status value={x.active ? 'Активен' : 'Заблокирован'} />
                      </td>
                      <td>
                        {can('employees.manage') && (
                          <button
                            onClick={() => open({ kind: 'staff', employee: x })}
                          >
                            {x.active ? 'Заблокировать' : 'Разблокировать'}
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {!data.items.length && (
              <Empty>
                <UsersRound />
                <h2>Сотрудников пока нет</h2>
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
          <button onClick={refreshPlugins}>
            <RefreshCw />
            Обновить
          </button>
        }
      >
        Расширения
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
                {p.plugin.enabled ? 'Включено' : 'Отключено'}
              </span>
              {can('extensions.manage') && (
                <button onClick={() => open({ kind: 'plugin', plugin: p })}>
                  <Settings2 />
                  Настроить
                </button>
              )}
            </div>
          </div>
          {p.error && <p role="alert">{p.error}</p>}
          {p.plugin.hooks?.map((h) => (
            <p key={h.point}>
              <small>
                {h.point} · порядок {h.order}
              </small>
            </p>
          ))}
          {p.layers?.map((l) => (
            <small key={l.route + l.mode}>
              Страница «{l.route}» ·{' '}
              {
                {
                  replace: 'полная замена',
                  before: 'перед содержимым',
                  after: 'после содержимого',
                  wrap: 'обёртка',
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
            <h2>Нет доступных расширений</h2>
          </Empty>
        </section>
      )}
    </>
  )
}
