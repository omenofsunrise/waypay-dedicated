import { useState } from 'react'
import { instance } from './api'
import { useWorkspace } from './model'

export function useSavedSearch(scope: string, initial?: string | null) {
  const { user } = useWorkspace()
  const key = JSON.stringify(['waypay.search.v1', instance, user.user_id, scope])
  const [value, setValue] = useState(() => {
    try {
      return initial ?? sessionStorage.getItem(key) ?? ''
    } catch {
      return initial ?? ''
    }
  })

  function update(text: string) {
    setValue(text)
    try {
      if (text) sessionStorage.setItem(key, text)
      else sessionStorage.removeItem(key)
    } catch {
      // Search still works when browser storage is disabled.
    }
  }

  return [value, update] as const
}
