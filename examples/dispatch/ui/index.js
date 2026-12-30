export function activate(ctx) {
  const { createElement: h, useState } = ctx.React
  const tasks = ctx.entity('tasks')
  ctx.register('page', function Queue({ can }) {
    const [error, fail] = useState('')
    const [busy, lock] = useState(false)
    const [revision, refresh] = useState(0)
    const reload = () => refresh(v => v + 1)
    const { data: page, more } = ctx.useInfiniteList('tasks:open', revision,
      batch => tasks.list({ state: 'open', ...batch }))
    async function finish(row) {
      fail('')
      lock(true)
      try {
        await tasks.update(row, row.values, 'done')
        reload()
      } catch (e) { fail(e.message) }
      finally { lock(false) }
    }
    const bar = { display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'center', justifyContent: 'space-between' }
    return h('section', { style: { display: 'grid', gap: 16 } },
      h('div', { style: bar },
        h('h2', null, 'Задачи проверки', page && ' · ' + page.total),
        h('button', { onClick: reload, disabled: busy }, 'Обновить')),
      error && h('p', { role: 'alert' }, error),
      page?.total === 0 && h('p', null, 'Когда договор отправят на проверку, здесь появится задача.'),
      page?.items.map(row => h('div', { key: row.id, style: { ...bar, borderTop: '1px solid var(--line)', paddingTop: 16 } },
        h('div', null, h('strong', null, 'Договор ', row.values.contract),
          h('div', null, 'Отправил ', row.values.author, ' · ', new Date(row.updated).toLocaleString('ru-RU'))),
        can('sales.create') && h('button', { className: 'primary', disabled: busy, onClick: () => finish(row) }, 'Завершить задачу'))),
      more)
  })
}
