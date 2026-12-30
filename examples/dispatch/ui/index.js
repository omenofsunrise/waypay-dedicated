export function activate(ctx) {
  const { createElement: h, useEffect, useState } = ctx.React
  const tasks = ctx.entity('tasks')
  ctx.register('page', function Queue({ can }) {
    const [page, show] = useState()
    const [error, fail] = useState('')
    const [busy, lock] = useState(false)
    const [revision, refresh] = useState(0)
    const [offset, move] = useState(0)
    const reload = () => refresh(v => v + 1)
    useEffect(() => {
      let active = true
      fail('')
      tasks.list({ state: 'open', offset, limit: 20 }).then(result => {
        if (!active) return
        if (!result.items.length && offset) move(0)
        else show(result)
      }, e => { if (active) fail(e.message) })
      return () => { active = false }
    }, [revision, offset])
    async function finish(row) {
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
      page?.total > 20 && h('div', { style: bar },
        h('button', { disabled: !offset, onClick: () => move(offset - 20) }, 'Назад'),
        h('button', { disabled: offset + 20 >= page.total, onClick: () => move(offset + 20) }, 'Далее')))
  })
}
