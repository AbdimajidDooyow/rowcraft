import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, message, request, type Project, type Workspace } from './api'
import { Datasets } from './datasets/Datasets'

type Props = { workspace: Workspace; token: string; expired: (error: unknown) => void }
type Draft = { project?: Project; name: string; deleting?: boolean; conflict?: boolean }

export function Projects({ workspace, token, expired }: Props) {
  const path = `/workspaces/${workspace.id}/projects`
  const [items, setItems] = useState<Project[]>()
  const [draft, setDraft] = useState<Draft>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const canWrite = workspace.role !== 'reader'
  const [opened, setOpened] = useState<Project>()

  function failed(e: unknown) {
    if (e instanceof ApiError && e.status === 401) expired(e)
    else setError(message(e))
  }

  useEffect(() => {
    if (opened) return
    let active = true
    request<Project[]>(path, token)
      .then(list => { if (active) setItems(list) })
      .catch(e => { if (active) failed(e) })
    return () => { active = false }
  }, [path, token, opened])

  function edit(next?: Draft) {
    setError('')
    setDraft(next)
  }

  function replace(id: string | undefined, updated?: Project) {
    setItems(old => {
      const rows = old?.filter(row => row.id !== id) ?? []
      if (updated) rows.push(updated)
      return rows.sort((a, b) => a.name.localeCompare(b.name))
    })
  }

  async function save(event: FormEvent) {
    event.preventDefault()
    if (!draft || busy) return
    const { project, name, deleting, conflict } = draft
    const url = project ? path + '/' + project.id : path
    setBusy(true)
    setError('')
    try {
      if (conflict) {
        const latest = await request<Project>(url, token)
        replace(project?.id, latest)
        edit({ ...draft, project: latest, conflict: false })
        return
      }
      const method = deleting ? 'DELETE' : project ? 'PATCH' : 'POST'
      const updated = await request<Project | undefined>(url, token, method,
        deleting ? undefined : { name }, project?.revision)
      replace(project?.id, updated)
      edit()
    } catch (e) {
      if (e instanceof ApiError && e.status === 412) setDraft({ ...draft, conflict: true })
      else failed(e)
    } finally {
      setBusy(false)
    }
  }

  if (opened) return <Datasets project={opened} token={token} canWrite={canWrite}
    path={path + '/' + opened.id + '/datasets'} expired={expired}
    back={() => { setItems(undefined); setOpened(undefined) }} />

  return <section>
    <div className="heading">
      <h1>Projects</h1>
      {canWrite && items && !draft && <button onClick={() => edit({ name: '' })}>New project</button>}
    </div>
    {draft && <form className="editor" onSubmit={save}>
      {draft.project && <p>{draft.deleting ? 'Permanently delete' : 'Renaming'} <strong>{draft.project.name}</strong> · Revision {draft.project.revision}</p>}
      {draft.deleting && <p role="alert">This removes every dataset, version, pipeline revision, profile and job in the project. This cannot be undone.</p>}
      {!draft.deleting && <>
        <label htmlFor="name">Project name</label>
        <input id="name" maxLength={100} required autoFocus disabled={busy}
          value={draft.name} onChange={e => setDraft({ ...draft, name: e.target.value })} />
      </>}
      {draft.conflict && <p role="alert">This project changed elsewhere. Load the latest revision and review it before continuing.</p>}
      <div className="actions">
        <button className={draft.deleting ? 'danger' : ''} disabled={busy || (!draft.deleting && !draft.name.trim())}>
          {draft.conflict ? 'Load latest' : draft.deleting ? 'Confirm deletion' : draft.project ? 'Save changes' : 'Create project'}
        </button>
        <button type="button" className="secondary" disabled={busy} onClick={() => edit()}>Cancel</button>
      </div>
    </form>}
    {error && <p role="alert">{error}</p>}
    {!items && !error && <p role="status">Loading projects…</p>}
    {items?.length === 0 && !draft && <div className="empty"><h2>No projects yet</h2>
      <p>{canWrite ? 'Create a project to get started.' : 'Projects will appear here when an editor creates one.'}</p>
    </div>}
    <ul>{items?.map(project => <li key={project.id}>
      <div><strong>{project.name}</strong><small>Revision {project.revision}</small></div>
      <div className="actions">
        <button disabled={!!draft} onClick={() => { setError(''); setOpened(project) }}>Open datasets</button>
        {canWrite && <>
          <button className="secondary" disabled={!!draft} onClick={() => edit({ project, name: project.name })}>Rename</button>
          <button className="link danger" disabled={!!draft} onClick={() => edit({ project, name: project.name, deleting: true })}>Delete</button>
        </>}
      </div>
    </li>)}</ul>
  </section>
}
