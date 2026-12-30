export function activate(ctx) {
  const h = ctx.React.createElement
  ctx.page('payment.history', 'after', function ReceiptNumber({ data }) {
    const payment = data.payment
    const code = payment?.extra?.[ctx.field('receipt')]
    return payment?.method === 'till:terminal' && code ? h('small', null, 'Чек №' + code) : null
  })
  ctx.page('payment.method.till.terminal', 'after', function Receipt() {
    return h('label', null, 'Номер чека', h('input', {
      name: ctx.field('receipt'), required: true, maxLength: 64, placeholder: 'Например, 1058',
    }))
  })
}
