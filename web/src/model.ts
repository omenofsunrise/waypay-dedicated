import { createContext, useContext } from 'react'
import type { Loaded } from './plugins'
import type { User } from './api'
export type List<T> = { items: T[] }
export type Staff = {
  membership_id: string
  full_name: string
  position: string
  department: string
  roles: string[]
  active: boolean
}
export type Action = {
  kind: 'role' | 'staff' | 'plugin'
  plugin?: Loaded
  employee?: Staff
}
export const Workspace = createContext<{
  user: User
  can: (key: string) => boolean
  returnList?: string
  scrollToTop?: () => void
  revision: number
  reload: () => void
  open: (action: Action) => void
  plugins: Loaded[]
  refreshPlugins: () => void
}>(null!)
export const useWorkspace = () => useContext(Workspace)

export function useColumns(table: 'clients' | 'payments' | 'schedule') {
  const { plugins } = useWorkspace()
  return plugins.flatMap(p => p.layers ?? []).filter(l => l.column?.table === table)
    .sort((a, b) => a.order - b.order || a.route.localeCompare(b.route))
}
