export function activate({ React, register, settings }) {
  const h = React.createElement
  function collected({ portfolio }) {
    const paid = Number(portfolio.paid)
    const total = paid + Number(portfolio.balance)
    const value = total ? Math.round((100 * paid) / total) : 0
    return h('div', { className: 'portfolio-ratio' },
      h('strong', null, settings.heading || 'Доля полученных средств'),
      h('progress', { value, max: 100, 'aria-label': 'Получено' }),
      h('b', null, value + ' %')
    )
  }
  register('overview', collected)
  register('contract', ({ contract }) => h('strong', null,
    'Оплачено по договору · ' + Math.round(100 * contract.paid / contract.amount) + ' %'
  ))
}
