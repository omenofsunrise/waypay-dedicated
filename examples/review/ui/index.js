export function activate(ctx) {
  const name = ctx.field('manager')
  ctx.formField('client', { id: 'manager', label: 'Куратор клиента', maxLength: 80 })
  ctx.column('clients', {
    id: 'manager', label: 'Куратор',
    render: ({ data }) => data.extra?.[name] || '—',
  })
  ctx.column('schedule', {
    id: 'remaining', label: 'К оплате',
    render: ({ data, money }) => money(data.row.amount - data.row.covered),
  })
  const pending = sale => sale.stages?.[ctx.id]?.code === 'pending'
  for (const [id, label] of [['pending', 'На проверку'], ['approved', 'Завершить проверку']]) {
    ctx.action('contract', {
      id, label, permission: 'sales.create',
      visible: sale => !sale.terminated_at && sale.balance > 0 && pending(sale) === (id === 'approved'),
      run: ({ data }) => ctx.stage(data, id),
    })
  }
}
