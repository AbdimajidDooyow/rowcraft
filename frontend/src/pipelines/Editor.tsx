import { useEffect, useRef, useState } from 'react'
import { ApiError, message, request } from '../api'
import type { Page, Version } from '../datasets/csv'
import { StepEditor } from '../datasets/StepEditor'
import type { Job } from '../datasets/Transform'
import { CombineEditor } from './CombineEditor'
import { Canvas } from './Canvas'
import { Monitor, states } from './Monitor'
import { addCombination, arrange, connect, incomingColumns, insert, isInput, order, remove, source, title,
  type Combination, type Draft, type Graph, type Pin, type Port, type Revision, type Run } from './graph'

type Props = {
  path: string; url: string; token: string; versions: Version[]; version: Version; bind: (v: Version) => void
  secondary?: Version; bindSecondary: (v?: Version) => void
  canWrite: boolean; busy: boolean; dirty: boolean; conflict: boolean; draft: Draft; record?: Revision; latest?: number
  runId?: string; issue?: { step?: number; text: string }; expired: (e: unknown) => void
  edit: (draft: Draft) => void; save: () => void; close: (pin?: Pin) => void
}

export function Editor({ path, url, token, versions, version, bind, secondary, bindSecondary, canWrite, busy, dirty, draft,
  record, latest, runId, issue, expired, edit, save, close, conflict }: Props) {
  const { graph, name } = draft
  const { nodes, edges, slot, secondarySlot } = graph
  const multi = graph.engine === 'multi-v1'
  const pathNodes = order(graph)
  const [selected, select] = useState(pathNodes[0]!.id)
  const [past, setPast] = useState<Draft[]>([])
  const [hint, setHint] = useState('')
  const [runs, setRuns] = useState<Run[]>(record?.runs ?? [])
  const [current, setCurrent] = useState(runId ?? runs[0]?.id)
  const [job, setJob] = useState<Job>()
  const [sending, setSending] = useState(false)
  const [failure, setFailure] = useState('')
  const submission = useRef('')
  const inspector = useRef<HTMLHeadingElement>(null)
  const { columns, error, retry } = useSchema(path, token, version, expired)
  const second = useSchema(path, token, multi ? secondary : undefined, expired)
  const active = nodes.find(n => n.id === selected) ?? pathNodes[0]!
  const upstream = source(graph, active.id)
  const run = runs.find(r => r.id === current)
  const savedNodes = record ? order(record.graph) : []
  const status = states(!dirty && job?.id === current ? job : undefined, savedNodes)
  const locked = busy || sending || !canWrite
  const mismatch = schemaMismatch(record?.columns, columns) || schemaMismatch(record?.secondaryColumns, second.columns)
  const haveSchemas = !!columns && (!multi || !!second.columns)
  const haveNames = !!slot.trim() && (!multi || (!!secondarySlot?.trim() && slot.trim() !== secondarySlot.trim()))
  const disconnected = nodes.find(n => (!isInput(n) && !source(graph, n.id)) ||
    (n.kind !== 'output' && !edges.some(e => e.source === n.id)) || (n.combine && !source(graph, n.id, 'right')))
  const structural = nodes.length < 3 ? 'Add a transformation between input and output.'
    : disconnected ? (multi ? 'Connect every input and operation to the output.' : 'Connect all nodes in one path.')
      : pathNodes.length !== nodes.length - (multi ? 1 : 0) ? 'Remove the cycle.' : ''
  const problem = structural || (!haveNames ? (multi ? 'Give the two inputs distinct names.' : 'Name the input.') : !name.trim() ? 'Name the pipeline.' : issue?.text)
  const invalid = disconnected ?? pathNodes[issue?.step || 0]
  const secondaryNode = nodes.find(n => n.kind === 'secondary')
  const connected = secondaryNode ? [pathNodes[0]!, secondaryNode, ...pathNodes.slice(1)] : pathNodes
  const display = [...connected, ...nodes.filter(n => !connected.includes(n))]
  const primaryColumns = columns ?? record?.columns ?? []
  const secondaryColumns = second.columns ?? record?.secondaryColumns ?? []
  const fieldChoices = incomingColumns(graph, primaryColumns, secondaryColumns, active.id)
  const rightChoices = incomingColumns(graph, primaryColumns, secondaryColumns, active.id, 'right')
  const inFlight = run && ['queued', 'running'].includes(job?.id === run.id ? job.state : run.state)
  const ready = !locked && !!record && !dirty && haveSchemas && !mismatch && !inFlight

  function change(graph: Graph, name = draft.name) {
    if (locked) return
    setPast([...past.slice(-49), draft])
    setHint('')
    edit({ graph, name })
  }
  function wire(from: string, target: string, port: Port = 'in') {
    const result = connect(graph, from, target, port)
    if (typeof result === 'string') setHint(result)
    else change(result)
    select(target)
  }
  function inspect(id: string) {
    select(id)
    inspector.current?.focus()
  }
  function add() {
    const id = crypto.randomUUID()
    change(insert(graph, active, primaryColumns, secondaryColumns, id))
    inspect(id)
  }

  function combine() {
    const id = crypto.randomUUID()
    change(addCombination(graph, crypto.randomUUID(), id))
    inspect(id)
  }

  function configure(value: Combination) {
    change({ ...graph, nodes: nodes.map(n => n === active ? { ...n, combine: value } : n) })
  }

  async function submit() {
    setSending(true)
    setFailure('')
    submission.current ||= crypto.randomUUID()
    try {
      const next = await request<Job>(url + '/runs', token, 'POST',
        { dataset: version.dataset, version: version.version, slot,
          secondary: multi && secondary ? { dataset: secondary.dataset, version: secondary.version, slot: secondarySlot } : undefined,
        }, undefined, submission.current)
      submission.current = ''
      setRuns([next, ...runs.filter(r => r.id !== next.id)])
      setCurrent(next.id)
      setJob(next)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) expired(e)
      else setFailure(e instanceof ApiError && e.status === 422 ? 'Check the named input bindings and schemas.'
        : e instanceof ApiError && e.status === 429 ? 'Worker queue full. Try again shortly.' : message(e))
    } finally {
      setSending(false)
    }
  }

  return <>
    <div className="pipeline-bar">
      <label>Pipeline name
        <input placeholder="Monthly cleanup" disabled={locked} value={name} maxLength={100}
          onChange={e => change(graph, e.target.value)} />
      </label>
      <label>Bind {slot || 'input'} to
        <select value={versions.indexOf(version)} disabled={busy || sending}
          onChange={e => { submission.current = ''; setFailure(''); bind(versions[Number(e.target.value)]!) }}>
          {versions.map((v, i) => <option key={i} value={i}>{v.name} · v{v.version} · {v.count} rows</option>)}
        </select>
      </label>
      {multi && <label>Bind {secondarySlot || 'second input'} to
        <select value={secondary ? versions.indexOf(secondary) : ''} disabled={busy || sending}
          onChange={e => { submission.current = ''; setFailure(''); bindSecondary(e.target.value === '' ? undefined : versions[Number(e.target.value)]) }}>
          <option value="">Choose a dataset version</option>
          {versions.map((v, i) => <option key={i} value={i}>{v.name} · v{v.version} · {v.count} rows</option>)}
        </select>
      </label>}
      <span role="status">{record ? 'Revision ' + record.revision : 'New draft'}{dirty && ' · Unsaved'}</span>
      {canWrite && <div className="actions">
        <button className="secondary" disabled={conflict || locked || !haveSchemas || !!structural || !haveNames || !name.trim() || (!!record && !dirty && !mismatch)}
          onClick={save}>Save revision</button>
        <button disabled={!ready} onClick={submit}>{sending ? 'Submitting…' : failure ? 'Retry submission' : 'Run pipeline'}</button>
      </div>}
    </div>
    {record && latest !== record.revision && <p className="notice">Historical revision. Running uses r{record.revision}. Saving edits appends after r{latest}.</p>}
    {mismatch && <p role="alert">Incompatible schema. Choose a version with the same ordered names and types{canWrite && ' or save a new revision for this schema'}.</p>}
    {error ? <p role="alert">{error} <button onClick={retry}>Retry</button></p> : !columns && <p role="status">Checking input…</p>}
    {multi && (second.error ? <p role="alert">{second.error} <button onClick={second.retry}>Retry second input</button></p>
      : !secondary ? <p role="status">Choose a dataset version for the second input.</p>
        : !second.columns && <p role="status">Checking second input…</p>)}
    {failure && <p role="alert">{failure}</p>}
    <section className="workbench" aria-label="Pipeline editor">
      <div className="board">
        <div className="dataset-title tools">
          <strong>{nodes.length} nodes</strong>
          {canWrite && <div className="actions">
            <button className="secondary" disabled={locked || !past.length} onClick={() => {
              edit(past.at(-1)!); setPast(past.slice(0, -1)); setHint('')
            }}>Undo</button>
            <button className="secondary" disabled={locked} onClick={() => change(arrange(graph))}>Arrange</button>
            <button disabled={!haveSchemas || locked || nodes.length >= (multi ? 19 : 18)} onClick={add}>+ Add transform</button>
            {!multi && <button className="secondary" disabled={!columns || locked || nodes.length >= 18} onClick={combine}>+ Combine inputs</button>}
          </div>}
        </div>
        <Canvas key={nodes.length} graph={graph} selected={active.id} select={select} {...{ locked, wire, change, status }} />
        <div className="sequence" role="group" aria-label="Nodes">
          {display.map((n, i) => <button key={n.id} className="secondary" aria-pressed={active.id === n.id}
            onClick={() => select(n.id)}>{i + 1}. {title(n)}{status.get(n.id) && ' · ' + status.get(n.id)}</button>)}
        </div>
        <div className="checks" tabIndex={0} role="status">
          {hint || problem ? <><span>{hint || problem}</span> {invalid && !hint && (disconnected || issue?.step) ?
            <button className="link" onClick={() => inspect(invalid.id)}>Review node</button> : null}</>
            : dirty ? 'Connected · Save to validate all operations.' : 'Connected · ' + graph.engine}
        </div>
      </div>
      <section className="inspector">
        <h2 ref={inspector} tabIndex={-1}>{title(active)}</h2>
        <fieldset disabled={locked} className="settings">
          {isInput(active) ? <>
            <label>Input name<input value={active.kind === 'secondary' ? secondarySlot ?? '' : slot} maxLength={100}
              onChange={e => change({ ...graph, [active.kind === 'secondary' ? 'secondarySlot' : 'slot']: e.target.value })} /></label>
            <p>Bind this name to a compatible version each time you run.</p>
          </> : <>
            <label>{active.combine ? 'Left table input' : 'Table input'}
              <select value={upstream ?? ''} onChange={e => wire(e.target.value, active.id)}>
                <option value="">Disconnected</option>
                {display.map((n, i) => n.kind !== 'output' && n !== active &&
                  <option value={n.id} key={n.id}>{i + 1}. {title(n)} · out</option>)}
              </select>
            </label>
            {active.combine && <label>Right table input
              <select value={source(graph, active.id, 'right') ?? ''} onChange={e => wire(e.target.value, active.id, 'right')}>
                <option value="">Disconnected</option>
                {display.map((n, i) => n.kind !== 'output' && n !== active &&
                  <option key={n.id} value={n.id}>{i + 1}. {title(n)} · out</option>)}
              </select>
            </label>}
            {!upstream && <p>Choose a source above or drag from an output port.</p>}
          </>}
          {active.combine && <CombineEditor operation={active.combine} left={fieldChoices} right={rightChoices} change={configure} />}
          {active.step && <StepEditor step={active.step} columns={fieldChoices} index={Math.max(0, display.indexOf(active) - 1)}
            change={step => change({ ...graph, nodes: nodes.map(n => n === active ? { ...n, step } : n) })}
            remove={() => { change(remove(graph, active.id)); select(pathNodes[0]!.id) }} />}
          {active.kind === 'output' && <p>Append a new version of {version.name}. The input stays unchanged.</p>}
        </fieldset>
        {issue && invalid === active && <p role="alert">{issue.text}</p>}
        <details className="source">
          <summary>{fieldChoices.length} incoming columns</summary>
          {fieldChoices.map((c, i) => <p key={i}>{c.name} · {c.type}</p>)}
        </details>
      </section>
    </section>
    <section className="history">
      <div className="dataset-title">
        <h2>Run history{record && ' · r' + record.revision}</h2>
        {run && <select aria-label="Run history" value={current} onChange={e => { setJob(undefined); setCurrent(e.target.value) }}>
          {runs.map(r => <option key={r.id} value={r.id}>{new Date(r.createdAt).toLocaleString()} · v{r.version} · {r.state}</option>)}
        </select>}
      </div>
      {!run ? <p>{record ? 'No runs for this revision.' : 'Save a revision to run this pipeline.'}</p> :
        <Monitor key={run.id} {...{ run, path, token, canWrite, close, expired }} nodes={savedNodes}
          name={versions.find(v => v.dataset === run.dataset)?.name ?? run.dataset}
          secondaryName={versions.find(v => v.dataset === run.secondary?.dataset)?.name}
          recover={inspect} update={next => {
            setJob(next)
            setRuns(items => items.map(r => r.id === next.id ? next : r))
          }} />}
    </section>
  </>
}

// A held schema response must never label a more recently selected binding.
function useSchema(path: string, token: string, v: Version | undefined, expired: Props['expired']) {
  const [result, setResult] = useState<{ v: Version; columns?: Page['columns']; error?: string }>()
  const [refresh, setRefresh] = useState(0)
  useEffect(() => {
    if (!v) return
    let live = true
    request<Page>(path + '/' + v.dataset + '/versions/' + v.version + '/preview', token, 'POST',
      { limit: 1, offset: 0 }).then(page => {
      if (live) setResult({ v, columns: page.columns })
    }).catch(e => {
      if (!live) return
      if (e instanceof ApiError && e.status === 401) expired(e)
      else setResult({ v, error: message(e) })
    })
    return () => { live = false }
  }, [v, path, token, refresh])
  return { ...(result?.v === v ? result : {}), retry: () => setRefresh(n => n + 1) }
}

function schemaMismatch(expected?: Page['columns'], actual?: Page['columns']) {
  return expected && actual && (expected.length !== actual.length ||
    expected.some((c, i) => c.name !== actual[i]?.name || c.type !== actual[i]?.type))
}
