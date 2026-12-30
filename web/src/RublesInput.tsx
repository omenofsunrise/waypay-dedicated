import { useRef } from 'react'
import { acceptsAmount, editRubles } from './rubles'

export function RublesInput({ onEdit, ...props }: {
  id?: string
  name: string
  defaultValue?: string
  placeholder?: string
  value?: string
  onEdit?: (value: string) => void
}) {
  const previous = useRef('')
  return (
    <input
      {...props}
      required
      inputMode="decimal"
      data-price={onEdit ? '' : undefined}
      pattern={onEdit ? '-?[0-9 ]+([.,][0-9]{1,2})?' : undefined}
      title={onEdit ? 'Введите число с точностью до двух знаков после запятой' : undefined}
      onFocus={event => { previous.current = event.currentTarget.value }}
      onBeforeInput={event => {
        if (!acceptsAmount(event.currentTarget, event.data) || /\s/.test(event.data))
          event.preventDefault()
      }}
      onPaste={event => {
        if (!acceptsAmount(event.currentTarget, event.clipboardData.getData('text')))
          event.preventDefault()
      }}
      onDrop={event => event.preventDefault()}
      onChange={(event) => {
        editRubles(event.currentTarget, props.value ?? previous.current)
        previous.current = event.currentTarget.value
        onEdit?.(event.currentTarget.value)
      }}
      onKeyDown={(event) => {
        const input = event.currentTarget
        const pos = input.selectionStart
        if (pos === null || pos !== input.selectionEnd) return
        // Skip the separator so deletion removes a digit on the first press.
        if (event.key === 'Backspace' && input.value[pos - 1] === ' ')
          input.setSelectionRange(pos - 1, pos - 1)
        if (event.key === 'Delete' && input.value[pos] === ' ')
          input.setSelectionRange(pos + 1, pos + 1)
      }}
    />
  )
}

