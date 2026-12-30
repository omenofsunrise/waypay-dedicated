import { Plus } from 'lucide-react'
import { Component, type ReactNode } from 'react'
import { api, date, money } from './api'
import { useWorkspace, type Action } from './model'
import type { Loaded, Layer, Slot, WidgetProps } from './plugins'

class Boundary extends Component<
  { children: ReactNode; fallback?: ReactNode },
  { failed: boolean }
> {
  state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  render() {
    return this.state.failed ? (
      <>
        <p role="alert">Ошибка компонента расширения</p>
        {this.props.fallback}
      </>
    ) : (
      this.props.children
    )
  }
}
export function Slots({
  list,
  slot,
  ...props
}: { list: Loaded[]; slot: Slot } & Omit<WidgetProps, 'can'>) {
  const { can } = useWorkspace()
  return list.map(({ plugin, views }) => {
    const View = views[slot]
    return View ? (
      <section
        className="card padded"
        key={plugin.sha256 + JSON.stringify(plugin.settings)}
      >
        <Boundary>
          <View {...props} can={can} />
        </Boundary>
      </section>
    ) : null
  })
}
export function Page({
  route,
  data,
  children,
}: {
  route: string
  data: unknown
  children?: ReactNode
}) {
  const { plugins, reload, open, can } = useWorkspace()
  const layers = plugins
    .flatMap((p) =>
      (p.layers || [])
        .filter((l) => l.route === route)
        .map((l) => ({
          ...l,
          id: p.plugin.id,
          key: route + p.plugin.sha256 + JSON.stringify(p.plugin.settings) + l.mode + ':' + (l.entry ?? ''),
        })),
    )
    .sort(
      (a, b) => a.order - b.order || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0),
    )
  const forMode = (mode: Layer['mode']) => layers.filter((l) => l.mode === mode)
  const props = { data, route, api, money, date, reload, open, can }
  function render(
    { render: View, key }: (typeof layers)[number],
    nested?: ReactNode,
    fallback?: ReactNode,
  ) {
    return (
      <Boundary key={key} fallback={fallback}>
        <View {...props}>{nested}</View>
      </Boundary>
    )
  }
  const replacements = forMode('replace')
  const base =
    replacements.length === 1
      ? render(replacements[0]!, undefined, children)
      : children
  const wrapped = forMode('wrap').reduceRight<ReactNode>(
    (body, l) => render(l, body, body),
    base,
  )
  return (
    <>
      {replacements.length > 1 && (
        <p role="alert">
          Конфликт замен страницы ({replacements.map((l) => l.id).join(', ')}).
          Открыта стандартная версия.
        </p>
      )}
      {forMode('before').map((l) => render(l))}
      {wrapped}
      {forMode('after').map((l) => render(l))}
    </>
  )
}
export function Title({
  children,
  actions,
}: {
  children: ReactNode
  actions?: ReactNode
}) {
  return (
    <div className="title">
      <h1>{children}</h1>
      <div className="actions">{actions}</div>
    </div>
  )
}
export function Create({
  perm,
  action,
  children,
  secondary = false,
}: {
  perm: string
  action: Action
  children: ReactNode
  secondary?: boolean
}) {
  const { can, open } = useWorkspace()
  return can(perm) ? (
    <button className={secondary ? '' : 'primary'} onClick={() => open(action)}>
      {<Plus />}
      {children}
    </button>
  ) : null
}
export function Wait({ error }: { error?: string }) {
  return error ? (
    <p role="alert">{error}</p>
  ) : (
    <div className="empty">Загрузка…</div>
  )
}
export function Status({ value }: { value: string }) {
  return <span className={'status ' + value}>{value}</span>
}
export function Empty({
  children = 'Записей пока нет',
}: {
  children?: ReactNode
}) {
  return <div className="empty">{children}</div>
}
