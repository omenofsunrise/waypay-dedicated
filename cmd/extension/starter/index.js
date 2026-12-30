export function activate(ctx) {
  const h = ctx.React.createElement
  function Hello() {
    const [message, set] = ctx.React.useState('Загрузка…')
    ctx.React.useEffect(() => {
      let active = true
      ctx.http('/hello/WayPay').then(
        result => { if (active) set(result.message) },
        error => { if (active) set(error.message) },
      )
      return () => { active = false }
    }, [])
    return h('section', { className: 'card padded' }, h('h2', null, message))
  }
  ctx.register('page', Hello)
  ctx.contractTab('hello', 'Приветствие', Hello)
}
