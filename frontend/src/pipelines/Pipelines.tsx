import { useEffect, useRef, useState } from 'react'
import { ApiError, message, request } from '../api'
import type { Version } from '../datasets/csv'
import type { Job } from '../datasets/Transform'
import { Editor } from './Editor'
import { empty, type Draft, type Info, type Pin, type Ref, type Revision } from './graph'
import './pipeline.css'

type Props = {
  path: string; project: string; token: string; versions: Version[]; initial: Version; canWrite: boolean
  job?: Job; expired: (e: unknown) => void; close: (pin?: Pin) => void
}

function key(ref?: Ref) {
  return ref ? ref.pipeline + '/revisions/' + ref.revision : ''
}

export default function Pipelines({ path, project, token, versions, initial, canWrite, job, expired, close }: Props) {
  const base = path.slice(0, -'/datasets'.length) + '/pipelines'
  const [list, setList] = useState<Info[]>()
  const [record, setRecord] = useState<Revision>()
  const [draft, setDraft] = useState<Draft>(empty)
  const [version, setVersion] = useState(initial)
  const [secondary, setSecondary] = useState<Version>()
  const [runId, setRunId] = useState(job?.id)
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState('')
  const [conflict, setConflict] = useState(false)
  const [issue, setIssue] = useState<{ text: string; step?: number }>()
  const [dirty, setDirty] = useState(false)
  const [session, setSession] = useState(0)
  const saveKey = useRef('')
  const generation = useRef(0)

  function fail(e: unknown) {
    if (e instanceof ApiError && e.status === 401) expired(e)
    else setError(message(e))
  }

  function discard() {
    return !dirty || window.confirm('Discard unsaved pipeline changes?')
  }

  async function open(id?: string, pin?: Pin, selectedRun?: string, secondaryPin?: Pin) {
    const ticket = ++generation.current
    setBusy(true)
    setError('')
    try {
      const items = await request<Info[]>(base, token)
      const target = id ?? key(job?.pipeline ?? items[0])
      const next = target ? await request<Revision>(base + '/' + target, token) : undefined
      if (ticket !== generation.current) return
      const source = pin ?? next?.example
      setVersion(versions.find(v => v.dataset === source?.dataset && v.version === source.version) ?? initial)
      const other = secondaryPin ?? next?.secondary
      setSecondary(versions.find(v => v.dataset === other?.dataset && v.version === other.version))
      setRunId(selectedRun)
      setRecord(next)
      setList(items)
      setIssue(undefined)
      setConflict(false)
      setDirty(false)
      setDraft(next ? { name: next.name, graph: next.graph } : empty)
      saveKey.current = ''
      setSession(n => n + 1)
    } catch (e) {
      if (ticket === generation.current) fail(e)
    } finally {
      if (ticket === generation.current) setBusy(false)
    }
  }

  useEffect(() => {
    open(undefined, job, job?.id, job?.secondary)
    return () => { generation.current++ }
  }, [])

  function edit(next: Draft) {
    setDirty(true)
    setDraft(next)
    setIssue(undefined)
    setError('')
    saveKey.current = ''
  }

  async function save(copy = false) {
    setBusy(true)
    setError('')
    const ticket = ++generation.current
    const parent = copy ? undefined : record
    const latest = list?.find(i => i.pipeline === parent?.pipeline)
    const { dataset, version: number } = version
    const definition = { ...draft, example: { dataset, version: number },
      secondary: draft.graph.secondarySlot && secondary ? { dataset: secondary.dataset, version: secondary.version } : undefined }
    saveKey.current ||= crypto.randomUUID()
    try {
      const info = await request<Info>(base + (parent ? '/' + parent.pipeline + '/revisions' : ''), token,
        'POST', definition, latest?.revision, saveKey.current)
      if (ticket === generation.current) await open(key(info))
    } catch (e) {
      if (ticket !== generation.current) return
      if (e instanceof ApiError && e.status === 412) {
        setConflict(true)
        saveKey.current = ''
      } else if (e instanceof ApiError && e.status === 422) {
        setIssue({ step: Number(e.step), text: e.step
          ? 'Check step ' + e.step + '. Choose existing columns, unique names and values that match the type.'
          : saveValidationMessage(e.code) })
      } else if (e instanceof ApiError && e.status === 400) setError('Reduce this pipeline to 64 KiB.')
      else fail(e)
    } finally {
      if (ticket === generation.current) setBusy(false)
    }
  }

  const latest = list?.find(i => i.pipeline === record?.pipeline)
  return <div className="pipelines">
    <div className="dataset-title">
      <button className="link back" disabled={busy} onClick={() => { if (discard()) close() }}>← Datasets</button>
      <small>{project} / Pipelines</small>
    </div>
    <div className="heading">
      <h1>Pipelines</h1>
      <div className="actions">
        {!!list?.length && <select aria-label="Revision history" disabled={busy} value={key(record)}
          onChange={e => { if (discard()) open(e.target.value) }}>
          {!record && <option value="">Unsaved pipeline</option>}
          {list.map(i => <option key={key(i)} value={key(i)}>{i.name} · r{i.revision} · {new Date(i.createdAt).toLocaleString()}</option>)}
        </select>}
        {canWrite && <button className="secondary" disabled={busy} onClick={() => { if (discard()) open('') }}>New pipeline</button>}
      </div>
    </div>
    {busy && <p role="status">Updating pipeline…</p>}
    {error && <p role="alert">{error} {!list && <button onClick={() => open()}>Retry</button>}</p>}
    {conflict && <p role="alert">A newer revision was saved elsewhere. Your draft is intact.
      <button className="secondary" disabled={busy} onClick={() => save(true)}>Save as new pipeline</button>
      <button className="link" disabled={busy} onClick={() => { if (discard()) open() }}>Reload history</button>
    </p>}
    {list && (!record && !canWrite ? <div className="empty">An editor can create the first pipeline.</div> :
      <Editor key={session} {...{ path, token, versions, version, secondary, canWrite, expired, busy, draft, record, dirty, issue, edit }}
        url={base + '/' + key(record)} runId={runId} bind={v => { setVersion(v); saveKey.current = '' }}
        bindSecondary={v => { setSecondary(v); saveKey.current = '' }}
        conflict={conflict} latest={latest?.revision} save={() => save()} close={pin => { if (discard()) close(pin) }} />)}
  </div>
}

function saveValidationMessage(code?: string) {
  if (code === 'incompatible_schema') return 'The selected columns have incompatible schemas. Check column names and types.'
  if (code === 'invalid_combination') return 'Check the operation and choose a valid column on both sides of each pair.'
  return 'Check the input names, connections and operation settings.'
}
