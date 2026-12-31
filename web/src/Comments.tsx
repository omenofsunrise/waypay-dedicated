import { tr, locale } from './terms'
import { Ui } from './Parts'
import { useState, type FormEvent } from 'react'
import { MessageSquareText, Send } from 'lucide-react'
import { api, message } from './api'
import { type ListPage, usePagedApi } from './InfiniteList'
import { useWorkspace } from './model'
import './comments.css'

type Comment = { id: string; author_name: string; mine: boolean; body: string; created_at: string }
const timestamp = new Intl.DateTimeFormat(locale, {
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
    <h2><MessageSquareText />{tr('comments.title')} {data && <small>{data.total}</small>}</h2>
    {writable && <form onSubmit={submit}>
      <Ui id="comments.body">
        <textarea aria-label={client ? tr('comments.client') : tr('comments.contract')}
          placeholder={client ? tr('comments.client_hint') : tr('comments.contract_hint')}
          rows={3} maxLength={2000} required disabled={busy} value={text}
          onChange={event => {
            edit(event.target.value)
            if (error) { setKey(crypto.randomUUID()); fail('') }
          }} />
      </Ui>
      <div className="line">
        <small>{text.length} / 2000</small>
        <Ui id="comments.send">
          <button className="primary" disabled={!text.trim() || busy}>
            <Send />{busy ? tr('comments.sending') : tr('comments.send')}
          </button>
        </Ui>
      </div>
      {error && <p role="alert">{error}</p>}
    </form>}
    {data?.total === 0 && <small>{tr('comments.empty')}</small>}
    {data?.items.map(comment => <article key={comment.id}>
      <div className="line">
        <b>{comment.mine ? tr('comments.me') : comment.author_name}</b>
        <time dateTime={comment.created_at}>{timestamp.format(new Date(comment.created_at))} {tr('comments.timezone')}</time>
      </div>
      <p>{comment.body}</p>
    </article>)}
    {more}
  </section>
}
