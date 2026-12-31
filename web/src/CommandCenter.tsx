import { useContext, useEffect, useEffectEvent, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { ChevronRight, X } from 'lucide-react'
import { Commands, eventShortcut, resolveCommands, type Command, type Section } from './commands'
import { actionIcon, actionStyle } from './actions'
import { Boundary, Ui } from './Parts'
import { instance, message, version } from './api'
import { useWorkspace } from './model'
import { tr } from './terms'

function CommandDialog({ item, close }: { item: Command; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  const { can, open, reload } = useWorkspace()
  useLayoutEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  const View = item.dialog!
  return <dialog ref={ref} aria-label={item.label} className="command-dialog"
    onCancel={close} onClick={e => { if (e.target === e.currentTarget) close() }}>
    <div>
      <div className="line"><h2>{item.label}</h2>
        <button type="button" aria-label={tr('dialog.close')} onClick={close}><X /></button>
      </div>
      <Boundary><View can={can} open={open} reload={reload} signal={item.signal!} close={close} /></Boundary>
    </div>
  </dialog>
}

export function CommandCenter({ sections, children }: { sections: Section[]; children: ReactNode }) {
  const { plugins, can, open, reload } = useWorkspace()
  const items = resolveCommands(sections, plugins, can)
  const [dialog, show] = useState<Command>()
  const [busy, setBusy] = useState<string>()
  const [error, fail] = useState('')
  const running = useRef(false)
  async function execute(item: Command) {
    if (item.signal?.aborted || running.current) return
    fail('')
    if (item.href) { location.hash = item.href; return }
    if (item.dialog) { show(item); return }
    if (!item.run || !item.signal) return
    running.current = true
    setBusy(item.id)
    const release = () => {
      running.current = false
      setBusy(undefined)
    }
    const signal = item.signal
    signal.addEventListener('abort', release, { once: true })
    try {
      await item.run({ can, open, reload, signal: item.signal })
      if (!item.signal.aborted) reload()
    } catch (e) {
      if (!item.signal.aborted) fail(message(e))
    } finally {
      signal.removeEventListener('abort', release)
      if (!signal.aborted) release()
    }
  }
  const keydown = useEffectEvent((event: KeyboardEvent) => {
    const shortcut = eventShortcut(event)
    if (!shortcut || document.querySelector('dialog[open]') ||
        (event.target instanceof Element && event.target.closest('input,textarea,select,[contenteditable],[role=textbox]'))) return
    const item = items.find(c => c.shortcut === shortcut)
    if (!item || item.signal?.aborted || running.current) return
    event.preventDefault()
    void execute(item)
  })
  useEffect(() => {
    const handle = (event: KeyboardEvent) => keydown(event)
    const close = () => show(undefined)
    window.addEventListener('keydown',handle)
    window.addEventListener('hashchange',close)
    return () => {
      window.removeEventListener('keydown',handle)
      window.removeEventListener('hashchange',close)
    }
  }, [])
  return <Commands.Provider value={{ items, execute, busy }}>
    {children}
    {dialog && items.some(c => c.id === dialog.id && c.signal === dialog.signal) &&
      <CommandDialog item={dialog} close={() => show(undefined)} />}
    {error && <div role="alert" className="command-error">{error}
      <button type="button" aria-label={tr('dialog.close')} onClick={() => fail('')}><X /></button>
    </div>}
  </Commands.Provider>
}

export function CommandButton({ item, home = false }: { item: Command; home?: boolean }) {
  const { execute, busy } = useContext(Commands)
  const label = home ? item.homeLabel ?? item.label : item.label
  const icon = actionIcon(home && item.icon === undefined ? item.homeIcon : item.icon)
  const title = busy === item.id ? tr('extension.running') : label
  const hint = !home && item.shortcut && <kbd>{item.shortcut}</kbd>
  const props = {
    style: actionStyle(item.color),
    title: item.shortcut ? label + ' · ' + item.shortcut : undefined,
    'aria-keyshortcuts': item.shortcut?.replace('Ctrl+', 'Control+'),
  }
  const control = item.href ? <a {...props} href={item.href}>{icon}{title}{hint}{!home && <ChevronRight />}</a> :
    <button {...props} type="button" className="quick-command" disabled={!!busy} onClick={() => execute(item)}>{icon}{title}{hint}{!home && <ChevronRight />}</button>
  if (!home) return <Ui id="search.command" data={{ id: item.id, title: item.label, aliases: item.aliases?.join(' ') }}>{control}</Ui>
  if (item.id === 'sales/new') return <Ui id="overview.new_contract" data={{ instance, version }}>{control}</Ui>
  if (item.id === 'clients/new') return <Ui id="overview.new_client" data={{ instance, version }}>{control}</Ui>
  return control
}

export function HomeCommands() {
  const { items } = useContext(Commands)
  return items.filter(c => c.home).map(item => <CommandButton key={item.id} item={item} home />)
}
