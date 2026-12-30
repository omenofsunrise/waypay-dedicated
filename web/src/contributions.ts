import { createElement as h, useState, type ComponentType } from 'react'
import { api, message } from './api'
import type { Layer, LayerProps, Points } from './plugins'
import type { Person } from './Clients'
import type { Contract } from './Sales'
import type { scheduleRows } from './schedule-rows'

type Targets = {
  contract: Contract
  client: Person
  payment: Points['payment.history']
  'contract.card': Points['contract.card']
}
type Tables = {
  clients: Person
  payments: Points['payment.history']
  schedule: { sale: Contract; row: ReturnType<typeof scheduleRows>[number] }
}
type Forms = {
  client: Person | undefined
  contract: Points['contract.create.fields']
  payment: Contract
}
type Entry<T> = {
  id: string
  label: string
  order?: number
  visible?: (data: T) => boolean
}
export type Contributions = {
  action: <K extends keyof Targets>(target: K, options: Entry<Targets[K]> & {
    permission?: string | string[]
    confirm?: string
    run: (props: LayerProps<Targets[K]>) => void | Promise<void>
  }) => void
  column: <K extends keyof Tables>(table: K, options: {
    id: string; label: string; order?: number; render: ComponentType<LayerProps<Tables[K]>>
  }) => void
  formField: <K extends keyof Forms>(form: K, options: Entry<Forms[K]> & {
    required?: boolean; placeholder?: string; maxLength?: number; pattern?: string
  }) => void
  stage: (contract: Pick<Contract, 'id' | 'stages'>, code: string) => Promise<void>
}

export function contributions(module: string, layers: Layer[], signal: AbortSignal): Contributions {
  function add(route: string, id: string, label: string, order: number, render: Layer['render'], table?: string) {
    if (!/^[a-z][a-z0-9_-]*$/.test(id) || !label.trim() || !Number.isSafeInteger(order) ||
      typeof render !== 'function' || layers.some(l => l.route === route && l.entry === id))
      throw Error('Некорректная или повторная регистрация элемента')
    layers.push({ route, entry: id, order, mode: 'after', render, column: table ? { table, label } : undefined })
  }
  return {
    stage(contract, code) {
      if (signal.aborted) return Promise.reject(Error('Расширение отключено'))
      return api('/sales/' + encodeURIComponent(contract.id) + '/stage', {
        module, code, revision: contract.stages?.[module]?.revision ?? 0,
      }, 'PUT')
    },
    action(target, options) {
      if (!['client', 'contract', 'payment', 'contract.card'].includes(target) || typeof options.run !== 'function')
        throw Error('Некорректное действие')
      add(target + '.actions', options.id, options.label, options.order ?? 0, function Action(props) {
        const [busy, setBusy] = useState(false)
        const [error, fail] = useState('')
        const context = props as LayerProps<Targets[typeof target]>
        const required = Array.isArray(options.permission) ? options.permission : options.permission ? [options.permission] : []
        if (required.some(key => !props.can(key)) || options.visible?.(context.data) === false) return null
        async function run() {
          if (busy || signal.aborted || (options.confirm && !window.confirm(options.confirm))) return
          setBusy(true)
          fail('')
          try {
            await options.run(context)
            if (!signal.aborted) props.reload()
          } catch (e) { fail(message(e)) }
          finally { setBusy(false) }
        }
        return h('span', { className: 'extension-action' },
          h('button', { type: 'button', disabled: busy, onClick: run }, busy ? 'Выполнение…' : options.label),
          error && h('small', { role: 'alert' }, error))
      })
    },
    column(table, options) {
      if (!['clients', 'payments', 'schedule'].includes(table)) throw Error('Неизвестная таблица')
      add('column.' + table + '.' + module + '.' + options.id, options.id, options.label,
        options.order ?? 0, options.render as Layer['render'], table)
    },
    formField(form, options) {
      if (!['client', 'payment', 'contract'].includes(form)) throw Error('Неизвестная форма')
      const route = form === 'contract' ? 'contract.create.fields' : form + '.fields'
      const name = 'wp:' + module + ':' + options.id
      add(route, options.id, options.label, options.order ?? 0, function Field({ data }) {
        if (options.visible?.(data as Forms[typeof form]) === false) return null
        return h('label', null, options.label + (options.required ? ' *' : ''),
          h('input', { name, required: options.required, placeholder: options.placeholder,
            maxLength: options.maxLength, pattern: options.pattern,
            defaultValue: form === 'client' ? (data as Person | undefined)?.extra?.[name] : undefined }))
      })
    },
  }
}
