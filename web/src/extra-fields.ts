import { tr } from './terms'
export function extraFields(data: FormData) {
  const values: Record<string, string> = {}
  for (const [key, value] of data) {
    if (!key.startsWith('wp:')) continue
    if (typeof value !== 'string' || Object.hasOwn(values, key))
      throw Error(tr('extension.extra_fields'))
    values[key] = value
  }
  return values
}
