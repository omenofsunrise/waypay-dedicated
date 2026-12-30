import { useRef } from 'react'
import { editName, namePattern } from './client-input'

type Props = {
  name: 'last_name' | 'first_name' | 'middle_name'
  suffix?: number
  after?: 'phone' | 'birth_date'
  value?: string
}

export function NameInput({ name, suffix, after = 'phone', value }: Props) {
  const keepSpace = useRef(false)
  const next = { last_name: 'first_name', first_name: 'middle_name', middle_name: after }[name]

  function target(input: HTMLInputElement) {
    if (!input.value.trim() || input.selectionStart !== input.value.length) return
    const field = input.form?.elements.namedItem(next + (suffix ?? ''))
    if (field instanceof HTMLInputElement && !field.disabled && field.type !== 'hidden') return field
  }

  return (
    <input
      name={name + (suffix ?? '')}
      defaultValue={value}
      required={name !== 'middle_name'}
      autoCapitalize="words"
      pattern={namePattern}
      title="Пробел — следующее поле. Shift + пробел — пробел внутри ФИО."
      onKeyDown={event => {
        keepSpace.current = event.shiftKey || event.altKey || event.ctrlKey || event.metaKey
        if (event.key !== ' ' || keepSpace.current || event.nativeEvent.isComposing) return
        const field = target(event.currentTarget)
        if (!field) return
        event.preventDefault()
        if (!event.repeat) field.focus()
      }}
      onChange={event => {
        const input = event.currentTarget
        const change = event.nativeEvent as InputEvent
        // Some virtual keyboards insert spaces without a Space keydown.
        if (!keepSpace.current && !change.isComposing && change.inputType === 'insertText' &&
            change.data === ' ' && input.value.endsWith(' ')) {
          const field = target(input)
          if (field) {
            input.value = input.value.trimEnd()
            field.focus()
          }
        }
        editName(input)
      }}
      onBlur={event => {
        keepSpace.current = false
        event.currentTarget.value = event.currentTarget.value.trim()
      }}
    />
  )
}
