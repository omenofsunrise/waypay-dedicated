import { Children, cloneElement, isValidElement, type CSSProperties, type MouseEvent, type ReactNode, type HTMLAttributes } from 'react'
import { ArrowRight, Archive, Check, Download, Eye, FileText, Pencil, Plus, Printer, RefreshCw, Star, Trash2, Undo2, UserPlus, Wallet, X, type LucideIcon } from 'lucide-react'
import { tr } from './terms'

const icons = {
  add: Plus, edit: Pencil, delete: Trash2, archive: Archive, check: Check, close: X,
  undo: Undo2, print: Printer, download: Download, view: Eye, contract: FileText,
  wallet: Wallet, client: UserPlus, star: Star, refresh: RefreshCw, arrow: ArrowRight,
}
const colors = { primary: '#007f89', danger: '#b42318', success: '#047857', neutral: '#475569' }

export type ActionOptions<T> = {
  label?: string
  icon?: keyof typeof icons | LucideIcon | null
  color?: keyof typeof colors | string
  order?: number
  permission?: string | string[]
  visible?: (data: T) => boolean
  hidden?: boolean
  confirm?: string | ((data: T) => string)
}
export type ButtonPatch<T> = ActionOptions<T> & {
  position?: 'start' | 'end'
  placement?: 'sidebar' | 'toolbar'
}

export function validateAction(o: ActionOptions<never>) {
  const permissions = o.permission === undefined ? [] : Array.isArray(o.permission) ? o.permission : [o.permission]
  if ((o.label !== undefined && (typeof o.label !== 'string' || !o.label.trim())) ||
      (o.order !== undefined && !Number.isSafeInteger(o.order)) ||
      (o.hidden !== undefined && typeof o.hidden !== 'boolean') ||
      (o.visible !== undefined && typeof o.visible !== 'function') ||
      (o.confirm !== undefined && typeof o.confirm !== 'function' && !(typeof o.confirm === 'string' && o.confirm.trim())) ||
      permissions.some(p => typeof p !== 'string' || !p.trim()) ||
      (o.icon != null && typeof o.icon !== 'function' &&
        !(typeof o.icon === 'string' && Object.hasOwn(icons, o.icon)) &&
        !(typeof o.icon === 'object' && '$$typeof' in o.icon)) ||
      (o.color !== undefined && (typeof o.color !== 'string' ||
        (!Object.hasOwn(colors, o.color) && !/^#(?:[\da-f]{3}|[\da-f]{6})$/i.test(o.color)))))
    throw Error(tr('extension.bad_action'))
}

export function allowed<T>(o: ActionOptions<T>, data: T, can: (key: string) => boolean) {
  const permissions = Array.isArray(o.permission) ? o.permission : o.permission ? [o.permission] : []
  return !o.hidden && permissions.every(p => can(p)) && (!o.visible || o.visible(data) === true)
}

export function confirmed<T>(o: ActionOptions<T>, data: T) {
  if (!o.confirm) return true
  const prompt = typeof o.confirm === 'function' ? o.confirm(data) : o.confirm
  return typeof prompt === 'string' && !!prompt.trim() && window.confirm(prompt)
}

export function actionStyle(color?: string): CSSProperties {
  if (!color) return {}
  const background = colors[color as keyof typeof colors] ?? color
  const hex = background.length === 4 ? background.slice(1).split('').map(x => x+x).join('') : background.slice(1)
  const rgb = parseInt(hex,16)
  const brightness = (rgb >> 16) * 299 + ((rgb >> 8) & 255) * 587 + (rgb & 255) * 114
  return { background, color: brightness >= 145000 ? '#101828' : '#fff', borderColor: background }
}

export function actionIcon(icon: ActionOptions<unknown>['icon']) {
  const Icon = typeof icon === 'string' ? icons[icon] : icon
  return Icon ? <Icon aria-hidden="true" size={18} /> : null
}

// Keep the original element, ref, form attributes, disabled state and event handlers.
export function configureButton(child: ReactNode, patches: ButtonPatch<unknown>[], data: unknown,
  can: (key: string) => boolean, route: string) {
  if (!patches.length) return child
  try {
    if (!patches.every(p => allowed(p,data,can))) return null
  } catch { return null }
  if (!isValidElement<HTMLAttributes<HTMLElement>>(child) || !['a','button'].includes(String(child.type))) return child
  const original = child.props
  const props: HTMLAttributes<HTMLElement> = {}
  const options: ButtonPatch<unknown> = Object.assign({}, ...patches)
  const { label, icon, color, position, order } = options
  if (color || position || order !== undefined) {
    props.style = { ...original.style, ...actionStyle(color),
      order: position === 'start' ? -2147483648 : position === 'end' ? 2147483647 : order ?? original.style?.order }
  }
  if (label) {
    if (original['aria-label']) props['aria-label'] = label
    if (original.title) props.title = label
  }
  if (label || icon !== undefined) {
    const parts = Children.toArray(original.children)
    const isIcon = (part: ReactNode) => isValidElement(part) &&
      (part.type === 'svg' || (typeof part.type === 'object' && 'render' in part.type))
    const glyph = icon === undefined ? parts.find(isIcon) : actionIcon(icon)
    const text = label ? (route.startsWith('navigation.item.') ? <span>{label}</span> : label)
      : parts.filter(part => !isIcon(part))
    props.children = <>{glyph}{text}</>
  }
  if (patches.some(p => p.confirm)) {
    props.onClickCapture = (event: MouseEvent<HTMLElement>) => {
      let approved: boolean
      try { approved = patches.every(p => confirmed(p,data)) }
      catch { approved = false }
      if (!approved) {
        event.preventDefault()
        event.stopPropagation()
        return
      }
      original.onClickCapture?.(event)
    }
  }
  return cloneElement(child, props)
}
