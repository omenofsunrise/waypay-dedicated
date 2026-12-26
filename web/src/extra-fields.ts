export function extraFields(data: FormData) {
  const values: Record<string, string> = {}
  for (const [key, value] of data) {
    if (!key.startsWith('wp:')) continue
    if (typeof value !== 'string' || Object.hasOwn(values, key))
      throw Error('Для каждого поля расширения нужно одно текстовое значение')
    values[key] = value
  }
  return values
}
