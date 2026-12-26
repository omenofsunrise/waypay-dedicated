// @param types are supplied by the host. Bundle without a second copy of React.
/** @param {import('../../../web/src/plugins').ExtensionContext} ctx */
export function activate(ctx) {
  const h = ctx.React.createElement
  const name = ctx.field('code')
  ctx.page('contract.create.fields', 'after', function Reference() {
    return h('label', null, 'Внешний номер',
      h('input', { name, placeholder: 'Например, CRM-1234', maxLength: 40 }))
  })
  ctx.contractTab('info', 'Внешний номер', function Info({ data }) {
    const code = data.extra?.[name] || ''
    const [result, set] = ctx.React.useState('')
    ctx.React.useEffect(() => {
      let active = true
      set('')
      if (code) ctx.rpc('normalize', { code }).then(
        value => { if (active) set(value.code) },
        () => { if (active) set('Сервис недоступен') },
      )
      return () => { active = false }
    }, [code])
    return h('section', { className: 'card padded' },
      h('h2', null, 'Внешний номер'),
      code ? result || 'Загрузка…' : 'Не указан',
      h(ctx.Point, { route: 'reference.details', data: { code } }))
  })
}
