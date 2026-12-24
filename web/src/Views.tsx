import { RefreshCw, Blocks, Settings2 } from 'lucide-react'
import { useData } from './api'
import { useWorkspace, type Staff, type List } from './model'
import { Page, Title, Wait, Create, Empty, Status } from './Parts'
export function Employees() {
  const { revision, can, open } = useWorkspace()
  const { data, error } = useData<List<Staff>>('/employees', revision)
  return (
    <>
      <Title
        actions={
          <>
            <Create perm="employees.manage" secondary action={{ kind: 'role' }}>
              Новая роль
            </Create>
            <Create perm="employees.manage" action={{ kind: 'staff' }}>
              Сотрудник
            </Create>
          </>
        }
      >
        Сотрудники
      </Title>
      {data ? (
        <Page route="employees" data={data}>
          <section className="card scroll">
            <table>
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
                    <td>{x.department}</td>
                    <td>{x.roles?.join(', ')}</td>
                    <td>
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
            {!data.items.length && <Empty>Сотрудники пока не добавлены</Empty>}
          </section>
        </Page>
      ) : (
        <Wait error={error} />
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
            <h2>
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
          <Empty>Нет доступных расширений</Empty>
        </section>
      )}
    </>
  )
}
