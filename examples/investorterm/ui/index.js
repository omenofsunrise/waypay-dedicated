/** @param {import('../../../web/src/plugins').ExtensionContext} ctx */
export function activate(ctx) {
  const { createElement: h, useState, useEffect } = ctx.React
  const agreements = ctx.entity('agreements')
  const format = iso => iso.split('-').reverse().join('.')
  function Term({ id, compact, writable }) {
    const [record, set] = useState()
    const [editing, edit] = useState(false)
    const [draft, change] = useState('')
    const [busy, saving] = useState(false)
    const [error, fail] = useState('')
    const [revision, retry] = useState(0)
    useEffect(() => {
      const controller = new AbortController()
      agreements.list({ id, limit: 1 }, controller.signal).then(result => {
        if (!controller.signal.aborted) set(result.items[0] ?? null)
      }).catch(e => { if (!controller.signal.aborted) fail(e.message) })
      return () => controller.abort()
    }, [id, revision])
    const until = record?.values.until
    async function save(value) {
      saving(true)
      try {
        const values = { investor_id: id, until: value }
        set(await (record ? agreements.update(record, values) : agreements.create(values)))
        edit(false)
      } catch (e) { fail(e.message) }
      finally { saving(false) }
    }
    const button = (label, action, primary = false) => h('button', {
      type: 'button', disabled: busy, className: primary ? 'primary' : undefined, onClick: action,
    }, label)
    if (error) return h('div', { className: 'iterm-error', role: 'alert' }, error, ' ',
      button('Обновить', () => { fail(''); set(undefined); edit(false); retry(revision + 1) }))
    if (record === undefined) return null
    if (compact) return until ? h('small', { className: 'iterm-hint' }, 'Последний платёж не позднее ' + format(until)) : null
    return h('div', { className: 'iterm' },
      editing ? h('label', null, 'Договор действует до включительно',
        h(ctx.DateInput, { name: 'investorterm.until', defaultValue: until, disabled: busy, required: true, onDate: change })) :
        h('div', null, h('small', null, 'Срок договора с инвестором'),
          h('strong', null, until ? 'До ' + format(until) + ' включительно' : 'Без ограничения')),
      writable && (editing ? h('div', { className: 'iterm-actions' },
        until && button('Снять ограничение', () => save('')),
        button('Отмена', () => edit(false)),
        h('button', { type: 'button', className: 'primary', disabled: busy || !draft || draft === until,
          onClick: () => save(draft) }, busy ? 'Сохранение…' : 'Сохранить')) :
        button(until ? 'Изменить срок' : 'Указать срок', () => { change(until ?? ''); edit(true) })))
  }
  ctx.page('investor.actions', 'before', ({ data, can }) =>
    data.investor_kind === 'person' ? h(Term, { key: data.id, id: data.id,
      writable: !data.archived_at && can('sales.investors') }) : null)
  ctx.page('contract.field.investor', 'after', ({ data }) =>
    data ? h(Term, { key: data, id: data, compact: true }) : null)
}
