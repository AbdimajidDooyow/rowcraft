import { useEffect } from 'react'
import { ComparisonCounts, RunDetails, type Job } from '../datasets/Transform'
import { outcomes, useJob } from '../datasets/useJob'
import { title, type Block, type Pin, type Run } from './graph'

type Props = {
  path: string; run: Run; token: string; canWrite: boolean; nodes: Block[]; name: string; secondaryName?: string
  expired: (e: unknown) => void; close: (pin: Pin) => void; recover: (id: string) => void
  update: (job: Job) => void
}

export function states(job: Job | undefined, nodes: Block[]) {
  const result = new Map<string, string>()
  if (!job) return result
  const current = job.attempts.at(-1)?.nodeIndex ?? 0
  nodes.forEach((n, i) => {
    result.set(n.id, job.state === 'succeeded' ? 'Succeeded' : job.state === 'queued' ? 'Queued'
      : i < current ? 'Completed' : i > current ? job.state === 'running' ? 'Waiting' : 'Skipped' : job.state)
  })
  return result
}

export function Monitor({ path, run, token, canWrite, nodes, name, secondaryName, expired, close, recover, update }: Props) {
  const base = path + '/' + run.dataset + '/versions/' + run.version + '/transforms'
  const { job, error, retry, active, busy, action, load } = useJob<Job>(base, token, expired, run.id)
  useEffect(() => { if (job) update(job) }, [job])
  if (error) return <p role="alert">{error} <button onClick={retry}>Retry</button></p>
  if (!job) return <p role="status">Loading run…</p>
  const last = job.attempts.at(-1)
  const failed = last && nodes[last.nodeIndex]
  const status = states(job, nodes)
  return <section className="monitor" aria-label="Run monitor">
    <div className="dataset-title">
      <strong role="status">{busy && action === 'DELETE' ? 'Canceling…' : 'Run ' + job.state}</strong>
      <small>Revision {job.pipeline?.revision} · {name} v{job.version}{job.secondary && ' + ' + (secondaryName ?? job.secondary.dataset) + ' v' + job.secondary.version} · {new Date(job.createdAt).toLocaleString()}</small>
      {canWrite && active && <button className="secondary" disabled={busy} onClick={() => load('DELETE', run.id)}>Cancel run</button>}
      {job.output && <button onClick={() => close({ dataset: run.dataset, version: job.output!.version })}>Open output v{job.output.version}</button>}
    </div>
    {active && <progress max={100} value={job.progress || undefined} aria-label="Run progress" />}
    {job.state === 'failed' && last && failed && <p role="alert">
      {title(failed)} failed. {outcomes[last.outcome] ?? 'Processing stopped'}. No version saved.{' '}
      {canWrite && <button className="secondary" onClick={() => recover(failed.id)}>Review failed node</button>}
    </p>}
    <div className="stages">{nodes.map((n, i) => {
      const count = job.output?.counts[i - 1]
      return <span key={n.id}>{i + 1}. {title(n)} · {status.get(n.id)}
        {count && <small>{count.input} in · {count.kept} kept · {count.removed} removed · {count.rejected} rejected</small>}
      </span>
    })}</div>
    {job.attempts.map(a => <p key={a.number}>Attempt {a.number} · {new Date(a.startedAt).toLocaleTimeString()}
      {a.endedAt && ' – ' + new Date(a.endedAt).toLocaleTimeString()} · Node {a.nodeIndex + 1} · {outcomes[a.outcome] ?? a.outcome}</p>)}
    <ComparisonCounts diff={job.output?.diff} />
    <RunDetails job={job} />
  </section>
}
