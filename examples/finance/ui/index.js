export function activate(ctx) {
  for (const [id, label, from, confirm] of [
    ['fee', 'Штраф 10%', [''], 'Начислить 10% на остаток каждого неоплаченного взноса?'],
    ['discount', 'Скидка 10%', ['', 'fee'], 'Уменьшить остаток каждого взноса на 10%?'],
    ['writeoff', 'Списать остаток', ['', 'fee', 'discount'], 'Списать весь текущий остаток и закрыть договор без получения денег?'],
  ]) {
    ctx.action('contract', {
      id, label, confirm, permission: ['sales.create', 'sales.pay'],
      visible: s => !s.terminated_at && s.balance > 0 &&
        from.includes(s.stages?.[ctx.id]?.code ?? ''),
      run: ({ data }) => ctx.stage(data, id),
    })
  }
}
