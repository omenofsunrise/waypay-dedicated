import { tr } from './terms'
import { Ui } from './Parts'
import { useEffect, useRef } from 'react'

export function ListEnd({ loading, error, next }: {
  loading: boolean; error?: string; next: () => void
}) {
  const marker = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (loading || error || !marker.current || !window.IntersectionObserver) return
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) next()
    }, { rootMargin: '320px 0px' })
    observer.observe(marker.current)
    return () => observer.disconnect()
  }, [loading, error, next])
  return <div ref={marker} className="list-end" aria-live="polite">
    {error && <span role="alert">{error}</span>}
    {loading ? <span>{tr('list.loading')}</span> :
      <Ui id="list.more"><button type="button" onClick={next}>{error ? tr('list.retry') : tr('list.more')}</button></Ui>}
  </div>
}

