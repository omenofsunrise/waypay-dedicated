const rubles = new Intl.NumberFormat('ru-RU', { style: 'currency', currency: 'RUB' })

export function activate({ React, register }) {
  register('contract', ({ contract }) => {
    const remaining = contract.amount - contract.paid
    return React.createElement('strong', null, 'К оплате · ' + rubles.format(remaining / 100))
  })
}
