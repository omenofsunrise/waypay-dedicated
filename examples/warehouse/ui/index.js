export function activate(ctx) {
  const { createElement: h, useState, useEffect } = ctx.React
  const products = ctx.entity('products')
  const requests = ctx.entity('requests')
  const labels = { new: 'К выдаче', issued: 'Выдано', cancelled: 'Отменено' }
  const limit = 15
  const layout = { display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'end' }

  ctx.register('page', function Warehouse({ can }) {
    const [page, show] = useState(null)
    const [catalog, setCatalog] = useState([])
    const [filter, select] = useState('')
    const [offset, move] = useState(0)
    const [revision, refresh] = useState(0)
    const [busy, lock] = useState(false)
    const [error, fail] = useState('')
    const write = can('sales.create')
    useEffect(() => {
      let active = true
      async function load() {
        const items = []
        let part
        do {
          part = await products.list({ limit: 100, offset: items.length })
          items.push(...part.items)
        } while (active && part.items.length && items.length < part.total)
        const result = await requests.list({ state: filter, offset, limit })
        if (!active) return
        setCatalog(items)
        if (!result.items.length && offset) move(Math.max(0, offset - limit))
        else show(result)
      }
      show(null)
      load().catch(e => { if (active) fail(e.message) })
      return () => { active = false }
    }, [filter, offset, revision])

    async function save(operation, form) {
      lock(true)
      fail('')
      try {
        await operation()
        form?.reset()
        if (form) { select(''); move(0) }
        refresh(v => v + 1)
      } catch (e) { fail(e.message) }
      finally { lock(false) }
    }
    function submit(operation) {
      return event => {
        event.preventDefault()
        const form = event.currentTarget
        const data = Object.fromEntries(new FormData(form))
        save(() => operation(data), form)
      }
    }
    const names = new Map(catalog.map(item => [item.id, item.values.title]))
    const counts = page?.counts ?? {}
    const button = (label, action, disabled = false, primary = false) =>
      h('button', { type: 'button', onClick: action, disabled: busy || disabled, className: primary ? 'primary' : '' }, label)
    return h('div', { style: { display: 'grid', gap: 20 } },
      h('div', { style: { ...layout, justifyContent: 'space-between' } },
        h('h2', null, 'Заявки на выдачу'),
        button('Обновить', () => { fail(''); refresh(v => v + 1) })),
      error && h('p', { role: 'alert' }, error),
      write && h('details', null,
        h('summary', { style: { cursor: 'pointer', color: 'var(--accent)' } }, 'Добавить товар в каталог'),
        h('form', { style: layout, onSubmit: submit(values => products.create(values)) },
          h('label', null, 'Название товара', h('input', { name: 'title', maxLength: 120, required: true })),
          h('button', { disabled: busy }, 'Добавить товар'))),
      write && (catalog.length
        ? h('form', { style: layout, onSubmit: submit(values => requests.create(values, 'new')) },
          h('label', { style: { flex: '1 1 200px' } }, 'Товар',
            h('select', { name: 'product', required: true, defaultValue: '' },
              h('option', { value: '', disabled: true }, 'Выберите товар'),
              catalog.map(p => h('option', { key: p.id, value: p.id }, p.values.title)))),
          h('label', null, 'Количество', h('input', { name: 'quantity', type: 'number', required: true, defaultValue: 1, min: 1, max: 999999 })),
          h('button', { className: 'primary', disabled: busy }, 'Создать заявку'))
        : page && h('p', null, 'Сначала добавьте товар в каталог.')),
      h('div', { style: layout }, Object.entries({ '': 'Все', ...labels }).map(([code, title]) =>
        h('button', { key: code, className: code === filter ? 'primary' : '', disabled: busy,
          onClick: () => { select(code); move(0) } },
        title, page ? ' · ' + (code ? counts[code] ?? 0 : Object.values(counts).reduce((a,b) => a+b, 0)) : ''))),
      !page ? !error && 'Загрузка…' : !page.items.length ? 'Заявок пока нет' :
        page.items.map(row => h('div', { key: row.id, style: { ...layout, alignItems: 'center', borderTop: '1px solid var(--line)', paddingTop: 14 } },
          h('strong', { style: { flex: '1 1 200px' } }, names.get(row.values.product) ?? row.values.product, ' · ', row.values.quantity, ' шт.'),
          h('span', null, labels[row.state]),
          write && row.state === 'new' && h('div', { style: layout },
            button('Выдать', () => save(() => requests.update(row, row.values, 'issued')), false, true),
            button('Отменить', () => save(() => requests.update(row, row.values, 'cancelled')))))),
      page && page.total > limit && h('div', { style: layout },
        button('Назад', () => move(offset - limit), !offset),
        button('Далее', () => move(offset + limit), offset + limit >= page.total)))
  })
}
