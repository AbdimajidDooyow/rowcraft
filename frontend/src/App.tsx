import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, message, request, type Workspace } from './api'
import { Projects } from './Projects'
import './studio.css'

function Brand() {
  return <div className="brand"><svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true">
    <rect width="32" height="32" rx="8" fill="#3157cb" />
    <path d="M7 8h18v4H7zm0 6h13v4H7zm0 6h8v4H7z" fill="white" />
  </svg>Rowcraft</div>
}

export function App() {
  const [token, setToken] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function signIn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const key = String(new FormData(form).get('key')).trim()
    form.reset()
    setBusy(true)
    setError('')
    try {
      const result = await request<{ token: string }>('/sessions', undefined, 'POST', { key })
      setToken(result.token)
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }

  if (token) return <Studio token={token} leave={notice => {
    setToken('')
    setError(notice)
  }} />
  return <main className="entry">
    <form className="login" onSubmit={signIn}>
      <Brand />
      <h1>Sign in to your workspace</h1>
      <p>Use the key from your Rowcraft administrator. Refreshing this page signs you out locally.</p>
      <label htmlFor="key">Sign-in key</label>
      <input type="password" name="key" id="key" autoComplete="off" required />
      {error && <p role="alert">{error}</p>}
      <button disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</button>
    </form>
  </main>
}

function Studio({ token, leave }: { token: string; leave: (notice: string) => void }) {
  const [spaces, setSpaces] = useState<Workspace[]>([])
  const [selected, setSelected] = useState('')
  const [error, setError] = useState('')
  const [refresh, setRefresh] = useState(0)
  const [busy, setBusy] = useState(false)
  const current = spaces.find(s => s.id === selected) ?? spaces[0]

  function failed(e: unknown) {
    if (e instanceof ApiError && e.status === 401) leave('Your session ended. Sign in again.')
    else setError(message(e))
  }

  useEffect(() => {
    let active = true
    setSpaces([])
    setError('')
    request<Workspace[]>('/workspaces', token)
      .then(items => { if (active) setSpaces(items) })
      .catch(e => { if (active) failed(e) })
    return () => { active = false }
  }, [token, refresh])

  async function signOut() {
    setBusy(true)
    try {
      await request('/sessions/current', token, 'DELETE')
      leave('')
    } catch {
      leave('Signed out locally. Server revocation could not be confirmed.')
    }
  }

  return <>
    <header><Brand /><button className="secondary" disabled={busy} onClick={signOut}>Sign out</button></header>
    <main className="workspace">
      <div className="toolbar">
        {current && <>
          <label htmlFor="workspace">Workspace</label>
          <select id="workspace" value={current.id} onChange={e => setSelected(e.target.value)}>
            {spaces.map(s => <option key={s.id} value={s.id}>{s.owner}</option>)}
          </select>
          <span className="role">{current.role}</span>
        </>}
        <button className="link" onClick={() => setRefresh(n => n + 1)}>Refresh workspaces</button>
      </div>
      {error && <p role="alert">{error}</p>}
      {!current && !error && <p role="status">Loading workspaces…</p>}
      {current && <Projects key={current.id} workspace={current} token={token} expired={failed} />}
    </main>
  </>
}
