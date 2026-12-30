import { useState, type FormEvent } from 'react'
import { MessageSquareText, Send } from 'lucide-react'
import { api, message } from './api'
import { type ListPage, usePagedApi } from './InfiniteList'
import { useWorkspace } from './model'
import './comments.css'

type Comment = { id: string; author_name: string; mine: boolean; body: string; created_at: string }
const timestamp = new Intl.DateTimeFormat('ru-RU', {
  dateStyle: 'medium', timeStyle: 'short', timeZone: 'Europe/Moscow',
})

export function Comments({ subject, id, readOnly }: { subject: 'clients' | 'sales'; id: string; readOnly?: boolean }) {
  const { can } = useWorkspace()
  const client = subject === 'clients'
  const writable = !readOnly && can(client ? 'people.comment' : 'sales.comment')
  const path = '/' + subject + '/' + id + '/comments'
  const [revision, refresh] = useState(0)
  const { data, more } = usePagedApi<ListPage<Comment>>(path, revision)
  const [text, edit] = useState('')
  const [busy, lock] = useState(false)
  const [error, fail] = useState('')
  const [key, setKey] = useState(() => crypto.randomUUID())

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !text.trim()) return
    lock(true)
    fail('')
    try {
      await api(path, { body: text.trim() }, 'POST', key)
      edit('')
      setKey(crypto.randomUUID())
      refresh(value => value + 1)
    } catch (e) {
      fail(message(e))
    } finally {
      lock(false)
    }
  }

  return <section className="card padded comment-thread">
    <h2><MessageSquareText />Комментарии {data && <small>{data.total}</small>}</h2>
    {writable && <form onSubmit={submit}>
      <textarea aria-label={client ? 'Комментарий к клиенту' : 'Комментарий к договору'}
        placeholder={client ? 'Напишите комментарий о клиенте' : 'Напишите комментарий к договору'}
        rows={3} maxLength={2000} required disabled={busy} value={text}
        onChange={event => {
          edit(event.target.value)
          if (error) { setKey(crypto.randomUUID()); fail('') }
        }} />
      <div className="line">
        <small>{text.length} / 2000</small>
        <button className="primary" disabled={!text.trim() || busy}>
          <Send />{busy ? 'Отправляем…' : 'Отправить'}
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
    </form>}
    {data?.total === 0 && <small>Комментариев пока нет</small>}
    {data?.items.map(comment => <article key={comment.id}>
      <div className="line">
        <b>{comment.mine ? 'Вы' : comment.author_name}</b>
        <time dateTime={comment.created_at}>{timestamp.format(new Date(comment.created_at))} МСК</time>
      </div>
      <p>{comment.body}</p>
    </article>)}
    {more}
  </section>
}
