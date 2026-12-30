export function activate(ctx) {
  ctx.action('contract', {
    id: 'defer', label: 'Отсрочить на 30 дней', permission: 'sales.create',
    visible: sale => !sale.terminated_at && sale.balance > 0 && !sale.stages?.[ctx.id],
    confirm: 'Перенести сроки всех непогашенных платежей на 30 дней от текущих дат графика? Суммы не изменятся. Повторная отсрочка недоступна.',
    run: ({ data }) => ctx.stage(data, 'granted'),
  })
}
