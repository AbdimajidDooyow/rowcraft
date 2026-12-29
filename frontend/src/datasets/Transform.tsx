import { useEffect, useState } from 'react'
import { ApiError, message, request } from '../api'
import type { Column, Values, Version } from './csv'
import type { Graph, Pin } from '../pipelines/graph'
import { Cells } from './Cells'
import { newStep, nextColumns, StepEditor, type Step } from './StepEditor'
import { outcomes, useJob } from './useJob'
import './transform.css'

type Counts = { input: number; kept: number; removed: number; rejected: number; invalid: number }
type Review = {
  columns: Column[]; sample: Values[]; counts: Counts[]
  suggestions: { step: Step; affected: number; row: number; first?: number; before: string; after: string | null }[]
}
type Plan = { engine: 'clean-v1'; steps: Step[] }
type Diff = { added: number; removed: number; changed: number; unchanged: number }

export type Job = {
  secondary?: Pin
  pipeline?: { pipeline: string; revision: number }
  dataset: string; version: number; createdAt: string; finishedAt: string | null
  id: string; state: string; progress: number; plan: Plan | { engine: 'multi-v1'; steps: null; graph: Graph }; attempts: { number: number; outcome: string; nodeIndex: number; startedAt: string; endedAt: string | null }[]
  output?: { version: number; checksum: string; counts: Counts[]; duplicates: number; diff?: Diff }
}
type Props = {
  base: string; token: string; version: Version; columns: Column[]; canWrite: boolean
  expired: (e: unknown) => void; open: (version: number) => void
}

function Totals({ counts }: { counts: Counts[] }) {
  return counts.map((c, i) => <p key={i}>Step {i + 1} · {c.input} in · {c.kept} kept · {c.removed} removed · {c.rejected} rejected
    {c.invalid > 0 && ' · ' + c.invalid + ' invalid'}</p>)
}

export function RunDetails({ job }: { job: Job }) {
  return <details className="source">
    <summary>Run details · {job.plan.engine}</summary>
    {job.pipeline && <p>Pipeline <code>{job.pipeline.pipeline}</code> · Revision {job.pipeline.revision}</p>}
    <p>Run <code>{job.id}</code></p>
    {job.attempts.map(a => <p key={a.number}>Attempt {a.number} · {outcomes[a.outcome] ?? a.outcome}</p>)}
    {job.plan.steps?.map((step, i) => <p key={i}>Step {i + 1} <code>{JSON.stringify(step)}</code></p>)}
    {job.plan.engine === 'multi-v1' && job.plan.graph.nodes.filter(n => n.step || n.combine)
      .map(n => <p key={n.id}><code>{JSON.stringify(n.step ?? n.combine)}</code></p>)}
    {job.output && <>
      <p>SHA-256 <code>{job.output.checksum}</code></p>
      <p>{job.output.duplicates} repeated rows across all columns</p>
    </>}
  </details>
}

export function ComparisonCounts({ diff }: { diff?: Diff }) {
  return diff && <dl className="diff-counts" aria-label="Comparison counts">
    <div><dt>Added</dt><dd>{diff.added}</dd></div>
    <div><dt>Removed</dt><dd>{diff.removed}</dd></div>
    <div><dt>Changed</dt><dd>{diff.changed}</dd></div>
    <div><dt>Unchanged</dt><dd>{diff.unchanged}</dd></div>
  </dl>
}

export function Lineage({ url, token, expired, inspect }: { inspect: (job: Job) => void; url: string; token: string; expired: Props['expired'] }) {
  const { job, error, retry } = useJob<Job>(url, token, expired)
  if (error) return <p role="alert">{error} <button onClick={retry}>Retry</button></p>
  return job ? <>{job.pipeline && <button className="link" onClick={() => inspect(job)}>Open pipeline revision {job.pipeline.revision}</button>}<ComparisonCounts diff={job.output?.diff} /><RunDetails job={job} /><Totals counts={job.output!.counts} /></> : <p>Loading run…</p>
}

export function Transform({ base, token, version, columns, canWrite, expired, open }: Props) {
  const [plan, setPlan] = useState<Plan>({ engine: 'clean-v1', steps: [] })
  const [dismissed, setDismissed] = useState<number[]>([])
  const [review, setReview] = useState<Review>()
  const [issue, setIssue] = useState('')
  const [reference, setReference] = useState<Job>()
  const [refresh, setRefresh] = useState(0)
  const { job, action, busy, active: running, error, load, retry } = useJob<Job>(base + '/transforms', token, expired)
  const active = !!job && running
  const { steps } = plan
  const schemas = [columns]
  for (const step of steps) schemas.push(nextColumns(schemas.at(-1)!, step))

  function edit(steps: Step[]) {
    setReference(undefined)
    setReview(undefined)
    setIssue('')
    setPlan({ engine: 'clean-v1', steps })
  }
  function reset() {
    setDismissed([])
    edit([])
  }

  useEffect(() => {
    let live = true
    const timer = window.setTimeout(() => {
      request<Review>(base + '/review', token, 'POST', plan).then(result => {
        if (live) setReview(result)
      }).catch(e => {
        if (!live) return
        if (e instanceof ApiError && e.status === 401) return expired(e)
        if (e instanceof ApiError && e.status === 422) {
          setIssue(e.step ? 'Check step ' + e.step + '. Choose existing columns, unique names and values that match the type.'
            : 'This draft exceeds the processing limits. Reduce the number of columns or size of values.')
        } else setIssue(e instanceof ApiError && e.status === 400 ? 'Reduce the draft to 64 KiB.' : message(e))
      })
    }, 220)
    return () => { live = false; window.clearTimeout(timer) }
  }, [base, token, plan, refresh])

  const output = job?.output
  const locked = busy || active || (!!error && action === 'POST')
  return <section className="clean" aria-label="Transformations">
    {(job || error || busy) && <section className="run">
      <div className="dataset-title">
        <strong role="status">{busy ? action === 'DELETE' ? 'Canceling…' : 'Checking run…'
          : output ? 'Saved version ' + output.version : job ? 'Run ' + job.state : 'Run unavailable'}</strong>
        <div className="actions">
          {active && canWrite && <button className="secondary" disabled={busy} onClick={() => load('DELETE', job.id)}>Cancel run</button>}
          {job && !locked && canWrite && <button className="secondary" onClick={() => { edit(job.plan.steps ?? []); setReference(job) }}>Load run steps</button>}
          {output && <button onClick={() => open(output.version)}>Open version {output.version}</button>}
        </div>
      </div>
      {error && <p role="alert">{error} <button onClick={retry}>Retry</button></p>}
      {active && <progress max={100} value={job.progress || undefined} aria-label="Run progress" />}
      {job?.state === 'failed' && <p role="alert">{outcomes[job.attempts.at(-1)?.outcome ?? ''] ?? 'Processing failed'}. No version saved.</p>}
      {output && reference?.output && reference.id !== job?.id && (reference.output.checksum === output.checksum
        ? <p role="status">Replay verified · Matches version {reference.output.version}</p>
        : <p role="alert">Replay differs from version {reference.output.version}. Check the run details.</p>)}
      {output && <Totals counts={output.counts} />}
      {job && <RunDetails job={job} />}
    </section>}
    <div className="dataset-title">
      <div><h3>{canWrite ? 'Cleaning draft' : 'Cleaning suggestions'} · v{version.version}</h3>
        <p>{canWrite ? steps.length + ' of 16 steps · Changes stay in this tab until you run.' : 'Only editors can run transformations.'}</p>
      </div>
      {canWrite && <button className="link" disabled={locked} onClick={reset}>New draft</button>}
    </div>
    {!steps.length && review && <section className="suggestions">
      <h4>Suggested fixes · all {version.count} rows</h4>
      {review.suggestions.length === dismissed.length && <p>No more suggestions for this draft.</p>}
      {review.suggestions.map((fix, i) => !dismissed.includes(i) && <article key={i}>
        <div>
          {fix.first ? <>
            <strong>All columns · Remove duplicate rows</strong>
            <p>Remove {fix.affected} repeats by typed value. Keep the first occurrence of each row.</p>
            <p>Rows {fix.first} and {fix.row} match → keep row {fix.first} only</p>
          </> : <>
            <strong>{fix.step.column} · {fix.step.op === 'trim' ? 'Trim whitespace'
              : fix.step.op === 'cast' ? 'Cast to ' + fix.step.target : 'Convert empty strings to null'}</strong>
            <p>{fix.step.op === 'cast' ? 'Most non-null values match this type. ' : ''}
              {fix.affected} {fix.step.op === 'trim' ? 'values with outer whitespace will be trimmed.'
                : fix.step.op === 'cast' ? 'invalid values will become null.' : 'empty strings will become null.'} No rows removed.</p>
            <p>Row {fix.row} · <code>{JSON.stringify(fix.before)}</code> → <code>{JSON.stringify(fix.after)}</code></p>
          </>}
        </div>
        {canWrite && <div className="actions">
          <button className="secondary" disabled={locked} onClick={() => edit([fix.step])}>Accept</button>
          <button className="link" onClick={() => setDismissed([...dismissed, i])}>Dismiss</button>
        </div>}
      </article>)}
    </section>}
    {canWrite && <>
      <fieldset disabled={locked} className="steps">
        {steps.map((step, i) => <StepEditor key={i} step={step} columns={schemas[i]!} index={i}
          change={s => edit(steps.map((old, j) => j === i ? s : old))}
          remove={() => edit(steps.filter((_, j) => j !== i))} />)}
        <button className="secondary" disabled={steps.length >= 16 || !review}
          onClick={() => edit([...steps, newStep(review!.columns)])}>+ Add step</button>
      </fieldset>
      {steps.length > 0 && review && <section className="sample">
        <h3>Preview · first {review.counts[0]!.input} input rows</h3>
        <Totals counts={review.counts} />
        <p>Showing {review.sample.length} output rows. Full counts may differ.</p>
        <div className="grid-scroll" role="region" tabIndex={0} aria-label="Preview after cleaning">
          <table>
            <thead><tr>{review.columns.map(c => <th key={c.name}>{c.name} · {c.type}</th>)}</tr></thead>
            <tbody>{review.sample.map((row, i) => <tr key={i}><Cells values={row} /></tr>)}</tbody>
          </table>
        </div>
      </section>}
      {!!steps.length && <div className="dataset-title">
        <p>Run on all {version.count} rows of v{version.version}. Save as a new version.</p>
        <button disabled={!review || locked || !!error} onClick={() => load('POST', '', plan)}>Run transformations</button>
      </div>}
    </>}
    {issue ? <p role="alert">{issue} <button className="secondary" onClick={() => { setIssue(''); setRefresh(refresh + 1) }}>Retry preview</button></p>
      : !review && <p role="status">Checking input…</p>}
  </section>
}
