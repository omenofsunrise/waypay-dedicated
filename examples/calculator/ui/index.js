const number = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 })
const rub = value => number.format(value) + ' ₽'
const decimal = text => Number(String(text).replace(',', '.'))
const title = 'Калькулятор рассрочки'

function nextMonth() {
  const now = new Date()
  const date = new Date(now.getFullYear(), now.getMonth() + 1, 1)
  const end = new Date(now.getFullYear(), now.getMonth() + 2, 0)
  date.setDate(Math.min(now.getDate(), end.getDate()))
  return [date.getFullYear(), date.getMonth() + 1, date.getDate()].map(x => String(x).padStart(2, '0')).join('-')
}

// Whole rubles for prices and rounding steps, hundredths for the rate.
// Keep exact fractions through the first ceiling (including a % advance).
export function calculate(form) {
  const price = Number(form.price), months = Number(form.months), step = Number(form.step)
  const rate = Math.round(decimal(form.rate) * 100)
  const initial = form.byPercent
    ? price * Math.round(decimal(form.percent) * 100)
    : Number(form.initial) * 10000
  if (initial > price * 10000) return { error: 'Взнос превышает стоимость товара' }
  if (!price || !months || !step || !form.date) return {}
  if (months > 1200) return { error: 'Укажите срок до 1 200 месяцев' }
  const markup = form.unit === '%' ? BigInt(price) * BigInt(rate) : BigInt(rate) * 100n
  const raw = BigInt(price) * 10000n + markup
  const tick = BigInt(step) * 10000n
  const total = Number((raw + tick - 1n) / tick) * step
  if (!Number.isSafeInteger(total) || total > Number.MAX_SAFE_INTEGER - months * step) return { error: 'Слишком большая сумма расчёта' }
  const debt = Number((BigInt(total) * 10000n - BigInt(initial) + tick - 1n) / tick) * step
  const payment = Math.ceil(debt / (months * step)) * step
  const [year, month] = form.date.split('-').map(Number)
  const last = new Date(year, month + months - 2, 1).toLocaleDateString('ru-RU', { month: 'long', year: 'numeric' })
  return { total, debt, payment, extra: total - price, last, advance: initial / 10000 }
}

function defaults() {
  let step
  try {
    step = localStorage.getItem('calculator.step')
  } catch { /* Storage is optional. */ }
  return { price: '', months: '', initial: '', percent: '', byPercent: false, rate: '', unit: '%',
    step: /^[1-9]\d{0,6}$/.test(step) ? step : '50', date: nextMonth() }
}

/** @param {import('../../../web/src/plugins').ExtensionContext} ctx */
export function activate(ctx) {
  const { createElement: h, useState, useRef } = ctx.React
  const paths = {
    calc: 'M6 2h12q2 0 2 2v16q0 2-2 2H6q-2 0-2-2V4q0-2 2-2ZM8 7h8M8 11h.1M12 11h.1M16 11h.1M8 15h.1M12 15h.1M16 15v4M8 19h.1M12 19h.1',
    close: 'M6 6l12 12M6 18 18 6',
    reset: 'M3 4v6h6M3 10a9 9 0 1 1 2 8',
    download: 'M12 3v12m-5-5 5 5 5-5M4 16v3q0 2 2 2h12q2 0 2-2v-3',
    file: 'M5 2h9l5 5v15H5ZM14 2v6h5M9 12h6M9 16h6',
  }
  const icon = (name, size = 21) => h('svg', {
    width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
    strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true,
  }, h('path', { d: paths[name] }))
  let open
  ctx.command({ id: 'calculate', label: title, aliases: ['платёж', 'рассчитать рассрочку', 'калькулятор'], run: () => open?.() })
  ctx.page('navigation.toolbar', 'before', function Calculator() {
    const ref = useRef(null)
    const priceInput = useRef(null)
    ctx.React.useEffect(() => {
      open = () => {
        ref.current?.showModal()
        priceInput.current?.focus()
      }
      return () => { open = undefined }
    }, [])
    const [f, set] = useState(defaults)
    const [resetKey, resetDate] = useState(0)
    const [error, fail] = useState('')
    const result = calculate(f)
    function update(key, value) {
      const patch = { [key]: value }
      if (key === 'step' && Number(value)) {
        try { localStorage.setItem('calculator.' + key, value) } catch { /* optional */ }
      }
      if (key === 'unit' && value !== f.unit) patch.rate = ''
      if (key === 'percent') patch.byPercent = true
      if (key === 'initial') patch.byPercent = false
      fail('')
      set({ ...f, ...patch })
    }
    function field(key, label, max, fraction = false) {
      let value = f[key]
      if (key === 'initial' && f.byPercent) value = f.percent ? number.format(f.price * decimal(f.percent) / 100) : ''
      if (key === 'percent' && !f.byPercent) value = f.initial && +f.price ? number.format(100 * f.initial / f.price) : ''
      if ((key === 'price' || key === 'initial' && !f.byPercent) && value) value = number.format(value)
      return h('label', null, label, h('input', {
        name: key, value, ref: key === 'price' ? priceInput : undefined, inputMode: fraction ? 'decimal' : 'numeric', autoComplete: 'off', placeholder: '0',
        onChange(e) {
          const text = e.target.value.replace(/\s/g, '')
          if (text.length > 16) return
          if (!(fraction ? /^\d*(?:[.,]\d{0,2})?$/ : /^\d*$/).test(text) || decimal(text) > max) return
          update(key, text)
        },
      }))
    }
    const rows = [
      ['Ежемесячный платёж', rub(result.payment)],
      ['Сумма долга', rub(result.debt)],
      ['Переплата', rub(result.extra)],
      ['Общая сумма', rub(result.total)],
      ['Последний платёж', result.last],
    ]
    function download(format) {
      const inputs = [
        ['Дата расчёта', new Date().toLocaleDateString('ru-RU')],
        ['Сумма рассрочки', rub(+f.price)],
        ['Срок, мес.', f.months], ['Первый платёж', f.date.split('-').reverse().join('.')],
        ['Первоначальный взнос', rub(result.advance) + ' (' + number.format(result.advance * 100 / f.price) + '%)'],
        ['Надбавка', number.format(decimal(f.rate)) + ' ' + f.unit], ['Округление', rub(+f.step)],
      ]
      try {
        const blob = format === 'pdf' ? pdf(inputs, rows) : word(inputs, rows)
        const link = document.createElement('a')
        link.href = URL.createObjectURL(blob)
        link.download = 'Расчёт рассрочки.' + format
        link.click()
        setTimeout(() => URL.revokeObjectURL(link.href), 30000)
      } catch { fail('Не удалось сохранить расчёт') }
    }
    return h(ctx.React.Fragment, null,
      h('button', { type: 'button', title, 'aria-label': title, 'aria-haspopup': 'dialog', onClick: () => open?.() },
        icon('calc')),
      h('dialog', { ref, className: 'wp-calc', 'aria-label': title },
        h('div', { className: 'wpc-head' }, h('span', null, icon('calc', 23)), h('h2', null, title),
          h('button', { 'aria-label': 'Закрыть', onClick: () => ref.current.close() }, icon('close'))),
        h('div', { className: 'wpc-body' },
          h('div', { className: 'wpc-fields' },
            field('price', 'Сумма рассрочки, ₽', 99999999999), field('months', 'Срок, мес.', 9999),
            field('initial', 'Взнос, ₽', 99999999999), field('percent', 'Взнос, %', 100, true),
            h('div', { className: 'wpc-rate' }, field('rate', 'Надбавка', 99999999999, true),
              ...['%', '₽'].map(unit => h('button', { key: unit, 'aria-pressed': unit === f.unit, onClick: () => update('unit', unit) }, unit))),
            h('label', null, 'Первый платёж', h(ctx.DateInput, { key: resetKey, name: 'calculator.first', defaultValue: f.date, onDate: date => update('date', date) })),
            field('step', 'Округление, ₽', 9999999)),
          h('section', { className: 'wpc-results', 'aria-live': 'polite' },
            h('div', { className: 'wpc-payment' },
              h('span', null, rows[0][0]),
              h('b', null, result.total ? rows[0][1] : '—'),
              h('svg', { viewBox: '0 0 340 120', preserveAspectRatio: 'none', 'aria-hidden': true },
                Array.from({ length: 14 }, (_, i) => h('path', {
                  key: i, d: 'M35 126 Q145 ' + (140 - i * 6) + ' 235 ' + (82 + i * 3) + ' T360 ' + (4 + i * 7),
                })))),
            h('div', { className: 'wpc-breakdown' }, rows.slice(1).map(([label, value]) =>
              h('div', { key: label }, h('span', null, label), h('b', null, result.total ? value : '—')))),
            (result.error || error) && h('small', { role: 'alert' }, result.error || error))),
        h('div', { className: 'wpc-foot' },
          h('button', { onClick: () => { set(defaults()); resetDate(n => n + 1); fail('') } }, icon('reset', 17), 'Сбросить'),
          h('button', { disabled: !result.total, onClick: () => download('docx') }, icon('file', 17), 'Word'),
          h('button', { disabled: !result.total, onClick: () => download('pdf') }, icon('download', 17), 'Скачать PDF'))))
  })
}

// A single A4 page. Rasterise locally so Cyrillic and ₽ work without an external font.
function pdf(inputs, rows) {
  const page = document.createElement('canvas')
  page.width = 1240
  page.height = 1754
  const g = page.getContext('2d')
  g.fillStyle = '#fff'
  g.fillRect(0, 0, page.width, page.height)
  g.fillStyle = '#006670'
  g.font = 'bold 52px sans-serif'
  g.fillText('Расчёт рассрочки', 80, 120)
  let y = 200
  for (const group of [inputs, rows]) {
    for (const [label, value] of group) {
      g.fillStyle = group === rows ? '#e6f4f4' : '#f5f7f8'
      g.fillRect(80, y, 1080, 88)
      g.fillStyle = '#374151'
      g.font = '30px sans-serif'
      g.textAlign = 'left'
      g.fillText(label, 104, y + 55, 480)
      g.fillStyle = '#101828'
      g.font = 'bold 30px sans-serif'
      g.textAlign = 'right'
      g.fillText(value, 1136, y + 55, 530)
      y += 96
    }
    y += 40
  }
  const image = Uint8Array.from(atob(page.toDataURL('image/jpeg', 0.96).split(',')[1]), c => c.charCodeAt(0))
  const parts = ['%PDF-1.4\n']
  const offsets = []
  function object(...body) {
    offsets.push(new Blob(parts).size)
    parts.push(offsets.length + ' 0 obj\n', ...body, '\nendobj\n')
  }
  object('<< /Type /Catalog /Pages 2 0 R >>')
  object('<< /Type /Pages /Kids [3 0 R] /Count 1 >>')
  object('<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /PageImage 4 0 R >> >> /Contents 5 0 R >>')
  object('<< /Type /XObject /Subtype /Image /Width 1240 /Height 1754 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ' + image.length + ' >>\nstream\n', image, '\nendstream')
  const paint = 'q 595 0 0 842 0 0 cm /PageImage Do Q'
  object('<< /Length ' + paint.length + ' >>\nstream\n' + paint + '\nendstream')
  const start = new Blob(parts).size
  parts.push('xref\n0 6\n0000000000 65535 f \n', ...offsets.map(n => String(n).padStart(10, '0') + ' 00000 n \n'),
    'trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n' + start + '\n%%EOF')
  return new Blob(parts, { type: 'application/pdf' })
}

// Minimal uncompressed ZIP for the three OOXML parts. File names are ASCII.
function word(inputs, rows) {
  const ns = 'http://schemas.openxmlformats.org/'
  const type = 'application/vnd.openxmlformats-officedocument.wordprocessingml'
  function paragraph(text, bold = false) {
    const escaped = text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
    return '<w:p><w:r>' + (bold ? '<w:rPr><w:b/><w:sz w:val="30"/></w:rPr>' : '') + '<w:t>' + escaped + '</w:t></w:r></w:p>'
  }
  const lines = group => group.map(pair => paragraph(pair.join(' — '))).join('')
  const files = {
    '[Content_Types].xml': '<Types xmlns="' + ns + 'package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/word/document.xml" ContentType="' + type + '.document.main+xml"/></Types>',
    '_rels/.rels': '<Relationships xmlns="' + ns + 'package/2006/relationships"><Relationship Id="rId1" Type="' + ns + 'officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>',
    'word/document.xml': '<w:document xmlns:w="' + ns + 'wordprocessingml/2006/main"><w:body>' +
      paragraph('Расчёт рассрочки', true) + lines(inputs) + paragraph('Результаты', true) + lines(rows) + '</w:body></w:document>',
  }
  const u16 = n => Uint8Array.of(n, n >>> 8)
  const u32 = n => Uint8Array.of(n, n >>> 8, n >>> 16, n >>> 24)
  const local = [], central = []
  for (const [name, content] of Object.entries(files)) {
    const bytes = new TextEncoder().encode(content)
    let crc = -1
    for (const byte of bytes) {
      crc ^= byte
      for (let i = 0; i < 8; i++) crc = (crc >>> 1) ^ ((crc & 1) ? 0xedb88320 : 0)
    }
    const header = [u16(20), u16(0), u16(0), u16(0), u16(33), u32(~crc), u32(bytes.length), u32(bytes.length), u16(name.length), u16(0)]
    central.push(u32(0x02014b50), u16(20), ...header, u16(0), u16(0), u16(0), u32(0), u32(new Blob(local).size), name)
    local.push(u32(0x04034b50), ...header, name, bytes)
  }
  const footer = [u32(0x06054b50), u32(0), u16(3), u16(3), u32(new Blob(central).size), u32(new Blob(local).size), u16(0)]
  return new Blob([...local, ...central, ...footer], { type: type + '.document' })
}
