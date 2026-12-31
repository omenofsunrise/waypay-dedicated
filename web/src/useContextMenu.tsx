import { useState, type MouseEvent } from 'react'
import { createPortal } from 'react-dom'
import { Ellipsis } from 'lucide-react'
import { ContextMenu, type Position } from './ContextMenu'
import { visibleMenus, type MenuTarget, type MenuTargets } from './contextMenus'
import { useWorkspace } from './model'
import { Ui } from './Parts'
import { tr } from './terms'

export function useContextMenu<K extends MenuTarget>(target: K, preview = false) {
  const { plugins, can } = useWorkspace()
  const [position, set] = useState<Position>()
  return (data: MenuTargets[K], title: string, profile = false) => {
    const nodes = visibleMenus(plugins,target,data,can)
    const client = !preview && target === 'client' && can('people.manage') ? data as MenuTargets['client'] : undefined
    if (!client && !nodes.length) return {}
    const id = 'payment' in data ? data.payment.id : 'membership_id' in data ? data.membership_id : data.id
    const label = tr(target === 'client' ? 'client.menu.title' : 'context.title', { name: title })
    const trigger = <button type="button" className="client-more" aria-haspopup="dialog"
      aria-label={label} onClick={event => {
        event.stopPropagation()
        const rect = event.currentTarget.getBoundingClientRect()
        set({ id, x: rect.right - 300, y: rect.bottom + 5 })
      }}><Ellipsis /></button>
    return {
      context(event: MouseEvent) {
        if (event.defaultPrevented || (event.target as Element).closest('input,textarea,select,[contenteditable=true]')) return
        event.preventDefault()
        event.stopPropagation()
        set({ id, x: event.clientX, y: event.clientY })
      },
      button: <>
        {target === 'client' ? <Ui id="client.menu.open" data={data}>{trigger}</Ui> : trigger}
        {position?.id === id && createPortal(<ContextMenu position={position} nodes={nodes} client={client}
          profile={profile} title={label} data={data} close={() => set(undefined)} />,document.body)}
      </>,
    }
  }
}
