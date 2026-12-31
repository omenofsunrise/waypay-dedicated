import { elements, type ButtonId } from './elements'
import { actionIcon, actionStyle, allowed, confirmed, validateAction, type ActionOptions, type ButtonPatch } from './actions'
import { tr } from './terms'
import { createElement as h, useState, type ComponentType } from 'react'
import { api, message } from './api'
import type { Layer, LayerProps, Points } from './plugins'
import type { Person } from './Clients'
import type { Contract } from './Sales'
import type { scheduleRows } from './schedule-rows'

type Targets = {
  overview: Points['overview.actions']
  investor: import('./Investors').Investor
  'navigation.sidebar': Points['navigation.sidebar']
  'navigation.toolbar': Points['navigation.toolbar']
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
type TargetData<K> = K extends keyof Targets ? Targets[K] : K extends keyof Points ? Points[K] : unknown
type NewAction<T> = ActionOptions<T> & {
  id: string
  label: string
  position?: 'before' | 'after'
  run: (props: LayerProps<T>) => void | Promise<void>
}
export type Contributions = {
  action: <K extends keyof Targets | ButtonId>(target: K,
    options: NewAction<TargetData<K>> | (K extends ButtonId ? ButtonPatch<TargetData<K>> : never)) => void
  column: <K extends keyof Tables>(table: K, options: {
    id: string; label: string; order?: number; render: ComponentType<LayerProps<Tables[K]>>
  }) => void
  formField: <K extends keyof Forms>(form: K, options: Entry<Forms[K]> & {
    required?: boolean; placeholder?: string; maxLength?: number; pattern?: string
  }) => void
  stage: (contract: Pick<Contract, 'id' | 'stages'>, code: string) => Promise<void>
}

export function contributions(module: string, layers: Layer[], signal: AbortSignal): Contributions {
  function add(route: string, id: string, label: string, order: number, render: Layer['render'], table?: string, mode: 'before' | 'after' = 'after') {
    if (!/^[a-z][a-z0-9_-]*$/.test(id) || !label.trim() || !Number.isSafeInteger(order) ||
      typeof render !== 'function' || layers.some(l => l.route === route && l.entry === id))
      throw Error(tr('extension.duplicate'))
    layers.push({ route, entry: id, order, mode, render, column: table ? { table, label } : undefined })
  }
  return {
    stage(contract, code) {
      if (signal.aborted) return Promise.reject(Error(tr('extension.disabled')))
      return api('/sales/' + encodeURIComponent(contract.id) + '/stage', {
        module, code, revision: contract.stages?.[module]?.revision ?? 0,
      }, 'PUT')
    },
    action(target, options) {
      if (signal.aborted) throw Error(tr('extension.disabled'))
      const button = elements.get(target)?.kind === 'button'
      const navigation = target === 'navigation.sidebar' || target === 'navigation.toolbar'
      const route = button || navigation ? target : target + '.actions'
      validateAction(options)
      if (!('run' in options)) {
        const patch = options as ButtonPatch<unknown>
        if (!button || 'id' in options || layers.some(l => l.route === route && l.patch) ||
            (patch.position !== undefined && !['start','end'].includes(patch.position)) ||
            (patch.placement !== undefined && (!target.startsWith('navigation.item.') ||
              !['sidebar','toolbar'].includes(patch.placement))))
          throw Error(tr('extension.bad_action'))
        layers.push({ route, entry: '@button', mode: 'wrap', order: options.order ?? 0,
          patch: { ...patch }, render: ({ children }) => children })
        return
      }
      if ((!button && !navigation && !['overview','investor','client','contract','payment','contract.card'].includes(target)) ||
          'placement' in options || typeof options.run !== 'function' || typeof options.id !== 'string' || typeof options.label !== 'string' ||
          (options.position !== undefined && !['before','after'].includes(options.position)))
        throw Error(tr('extension.bad_action'))
      const config = { ...options }
      add(route, config.id, config.label, config.order ?? 0, function Action(props) {
        const [busy, setBusy] = useState(false)
        const [error, fail] = useState('')
        const context = props as LayerProps<TargetData<typeof target>>
        if (signal.aborted || !allowed(config,context.data,props.can)) return null
        async function run() {
          if (busy || signal.aborted) return
          try {
            if (!allowed(config,context.data,props.can) || !confirmed(config,context.data) || signal.aborted) return
            setBusy(true)
            fail('')
            await config.run(context)
            if (!signal.aborted) props.reload()
          } catch (e) { fail(message(e)) }
          finally { setBusy(false) }
        }
        return h('span', { className: 'extension-action' },
          h('button', { type: 'button', style: actionStyle(config.color), disabled: busy, onClick: run },
            actionIcon(config.icon), busy ? tr('extension.running') : config.label),
          error && h('small', { role: 'alert' }, error))
      }, undefined, config.position)
    },
    column(table, options) {
      if (!['clients', 'payments', 'schedule'].includes(table)) throw Error(tr('extension.table'))
      add('column.' + table + '.' + module + '.' + options.id, options.id, options.label,
        options.order ?? 0, options.render as Layer['render'], table)
    },
    formField(form, options) {
      if (!['client', 'payment', 'contract'].includes(form)) throw Error(tr('extension.form'))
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
