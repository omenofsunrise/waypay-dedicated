export const periods = ['morning','day','evening','night'] as const
export type Period = typeof periods[number]

export function dayPeriod(hour: number): Period {
  if (hour < 5 || hour >= 22) return 'night'
  if (hour < 12) return 'morning'
  if (hour < 18) return 'day'
  return 'evening'
}
