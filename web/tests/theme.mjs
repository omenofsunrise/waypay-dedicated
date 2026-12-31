import assert from 'node:assert/strict'

export async function testTheme(server) {
  const { themeRegistry, resolveTheme } = await server.ssrLoadModule('/src/theme.ts')
  const { dayPeriod } = await server.ssrLoadModule('/src/dayPeriod.ts')
  assert.deepEqual([0,4,5,11,12,17,18,21,22,23].map(dayPeriod),
    ['night','night','morning','morning','day','day','evening','evening','night','night'])
  const banner = themeRegistry(new AbortController().signal)
  const image = 'data:image/png;base64,AAAA'
  const moon = 'data:image/webp;base64,BBBB'
  banner.theme({banner:image, sections:{overview:{banner:{night:moon}}}})
  assert.deepEqual(resolveTheme([banner],'overview').banner,{morning:image,day:image,evening:image,night:moon})
  assert.equal(resolveTheme([banner],'sales').banner.night,image)
  assert.throws(() => banner.theme({banner:{noon:image}}))
  assert.throws(() => banner.theme({banner:'https://example.org/a.png'}))
  const controller = new AbortController()
  const a = themeRegistry(controller.signal)
  const b = themeRegistry(controller.signal)
  a.theme({
    name: 'Test', mode: 'system', font: 'Arial, sans-serif', radius: 0,
    light: { colors: { accent:'#abc' } }, dark: { colors: { accent:'#123456' } },
    sections: {
      sales: { buttons:{ radius:12 }, dark:{ name:'Night' } },
      'sales/new': { cards:{ padding:18 } },
      'module/stock': { mode:'dark', tables:{ header:'#fed' } },
    },
  })
  b.theme({ name:'Second', buttons:{ radius:3, primary:'#333' } })
  const list = [a,b]
  const page = resolveTheme(list,'sales/new',undefined,true)
  assert.equal(page.name,'Night')
  assert.equal(page.vars['--accent'],'#123456')
  assert.equal(page.vars['--button-radius'],'12px')
  assert.equal(page.vars['--card-padding'],'18px')
  assert.equal(page.vars['--radius'],'0px')
  assert.equal(resolveTheme(list,'sales','light',true).vars['--accent'],'#abc')
  assert.equal(resolveTheme(list,'overview').name,'Second')
  assert.equal(resolveTheme(list,'module/stock').vars['--table-header'],'#fed')
  assert.equal(resolveTheme([b],'sales').vars['--button-radius'],'3px')
  assert.deepEqual(resolveTheme([],'sales').vars,{})
  const count = a.themes.length
  for (const option of [{name:'x',sections:{bad:{}}},{colors:{accent:'url(x)'}},{buttons:{radius:-5}},
    {spacing:Infinity},{font:'invalid; color:red'},{logo:'https://example.com'},{mode:'other'},{dark:{mode:'light'}}])
    assert.throws(()=>a.theme(option))
  assert.equal(a.themes.length,count)
  controller.abort()
  assert.throws(()=>a.theme({mode:'dark'}))
}
