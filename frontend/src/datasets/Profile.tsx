import { useEffect, useRef, useState } from 'react'
import { ApiError, message, request } from '../api'

type Metrics = {
  name: string; type: string; nulls: number; empty: number; distinct: number; repeated: number
  whitespace: number; maxLength: number; expected: string; violations: number; outliers: number
  range: { min: string; max: string; mean: string; median: string; q1: string; q3: string } | null
}
type Result = { method: 'full'; rows: number; duplicates: number; columns: Metrics[] }
type Job = {
  id: string; state: 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'
  progress: number; createdAt: string; finishedAt: string | null; result: Result | null
  attempts: { number: number; startedAt: string; outcome: string }[]
}
type Props = { url: string; token: string; canWrite: boolean; expired: (e: unknown) => void }
type Action = 'GET' | 'POST' | 'DELETE'
const outcomes: Record<string, string> = {
  expired: 'Worker lost its lease', transient: 'Temporary service interruption',
  integrity: 'Source verification failed', resource_limit: 'Analysis exceeded the worker budget',
  timeout: 'Analysis timed out', access_revoked: 'Editor access was removed',
}

export function Profile({ url, token, canWrite, expired }: Props) {
  const [job, setJob] = useState<Job>()
  const [action, setAction] = useState<Action>('GET')
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState('')
  const key = useRef('')
  const generation = useRef(0)
  const timer = useRef<number | undefined>(undefined)
  const active = job?.state === 'running' || job?.state === 'queued'

  async function load(method: Action, id = '') {
    window.clearTimeout(timer.current)
    const ticket = ++generation.current
    setAction(method)
    setError('')
    if (!id || method !== 'GET') setBusy(true)
    if (method === 'POST' && !key.current) key.current = crypto.randomUUID()
    try {
      const next = await request<Job | undefined>(id ? url + '/' + id : url, token, method,
        undefined, undefined, method === 'POST' ? key.current : undefined)
      if (ticket !== generation.current) return
      key.current = ''
      setJob(next)
      if (next?.state === 'queued' || next?.state === 'running') {
        timer.current = window.setTimeout(() => load('GET', next.id), 800)
      }
    } catch (e) {
      if (ticket !== generation.current) return
      if (e instanceof ApiError && e.status === 401) return expired(e)
      if (e instanceof ApiError && [403, 404].includes(e.status)) setJob(undefined)
      setError(e instanceof ApiError && e.status === 429 ? 'Profile queue is full. Try again shortly.'
        : e instanceof ApiError && e.status === 409 ? 'This request key belongs to a different version.' : message(e))
    } finally {
      if (ticket === generation.current) setBusy(false)
    }
  }

  useEffect(() => {
    load('GET')
    return () => { generation.current++; window.clearTimeout(timer.current) }
  }, [url, token])

  const last = job?.attempts.at(-1)
  const status = busy ? (action === 'DELETE' ? 'Canceling profile…' : action === 'POST' ? 'Submitting…' : 'Loading profile…')
    : active ? (job.state === 'queued' ? last ? 'Waiting to retry' : 'Queued' : 'Processing')
    : job?.result ? 'Profile complete' : job?.state === 'failed' ? 'Profile failed'
    : job ? 'Profile canceled' : 'No profile yet'
  return <section className="profile" aria-label="Quality profile">
    <div className="dataset-title">
      <div>
        <div role="status"><h3>{status}{active && !!job.progress && ' · ' + job.progress + '%'}</h3></div>
        {!job && !error && <p>Check all rows for missing values, duplicates, type mismatches and unusual ranges.</p>}
        {job && <p>{new Date(job.finishedAt ?? job.createdAt).toLocaleString()} · Attempts used {job.attempts.length}/3</p>}
      </div>
      {!busy && !error && canWrite && (active
        ? <button className="secondary" onClick={() => load('DELETE', job.id)}>Cancel profile</button>
        : <button onClick={() => load('POST')}>{job ? 'Run again' : 'Run profile'}</button>)}
      {!busy && !error && !canWrite && !active && <button className="secondary" onClick={() => load('GET')}>Refresh profile</button>}
    </div>
    {error && <p role="alert">{error} <button className="secondary"
      onClick={() => load(action, action === 'POST' ? '' : job?.id)}>Retry</button></p>}
    {active && !error && <progress aria-label="Profile progress" max={100} value={job.progress || undefined} />}
    {job?.state === 'failed' && last && <p role="alert">{outcomes[last.outcome] ?? 'Processing failed'}. Review attempts before retrying.</p>}
    {job && last && <details className="source">
      <summary>Attempt history</summary>
      {job.attempts.map(a => <p key={a.number}>Attempt {a.number} · {new Date(a.startedAt).toLocaleString()} · {outcomes[a.outcome] ?? a.outcome}</p>)}
    </details>}
    {job?.result && <Report key={job.id} result={job.result} />}
  </section>
}

const count = (n: number) => n.toLocaleString()

function Report({ result }: { result: Result }) {
  const { rows, duplicates, columns } = result
  const [index, setIndex] = useState(0)
  const selected = columns[index]
  if (!selected) return <p role="alert">Column statistics unavailable.</p>
  const stats = selected.range
  const sum = (key: 'nulls' | 'empty' | 'violations') => columns.reduce((total, c) => total + c[key], 0)
  const findings = columns.flatMap((c, i) => [
    { i, n: c.violations, rule: 'outside the majority type (' + c.expected + ')' },
    { i, n: c.outliers, rule: 'outside the 1.5 × IQR fences' },
    { i, n: c.whitespace, rule: 'with leading or trailing whitespace' },
    { i, n: c.nulls, rule: 'null' }, { i, n: c.empty, rule: 'empty' },
  ]).filter(f => f.n).sort((a, b) => b.n - a.n)
  return <>
    <p className="coverage">Full scan · All {count(rows)} rows · No sampling</p>
    <dl className="metrics">{Object.entries({ 'Duplicate rows': duplicates, 'Null cells': sum('nulls'),
      'Empty strings': sum('empty'), 'Type violations': sum('violations') }).map(([label, n]) =>
      <div key={label}><dt>{label}</dt><dd>{n.toLocaleString()}</dd></div>)}</dl>
    <details className="findings" open>
      <summary>Quality findings ({findings.length + Number(duplicates > 0)})</summary>
      {duplicates > 0 && <p><strong>{count(duplicates)}</strong> {duplicates === 1 ? 'row repeats' : 'rows repeat'} an earlier row across all columns.</p>}
      {!duplicates && !findings.length && <p>No issues detected by these rules.</p>}
      {findings.map(f => <p key={f.i + f.rule}><strong dir="auto">{columns[f.i]?.name}</strong> · {count(f.n)} {f.rule}</p>)}
    </details>
    <h3>Column statistics</h3>
    <div className="grid-scroll" role="region" tabIndex={0} aria-label="Scrollable column statistics">
      <table aria-label="Column statistics">
        <thead><tr>{['Column', 'Type', 'Distinct', 'Repeats', 'Null', 'Empty', 'Violations', 'Outliers'].map(h =>
          <th key={h} scope="col">{h}</th>)}</tr></thead>
        <tbody>{columns.map((c, i) => <tr key={i}>
          <th scope="row"><button className="link" aria-pressed={i === index} dir="auto" onClick={() => setIndex(i)}>{c.name}</button></th>
          {[c.type, c.distinct, c.repeated, c.nulls, c.empty, c.violations, c.outliers].map((v, j) =>
            <td key={j}>{v.toLocaleString()}</td>)}
        </tr>)}</tbody>
      </table>
    </div>
    <div className="distribution" aria-live="polite">
      <strong dir="auto">{selected.name}</strong>
      <p>Longest value · {count(selected.maxLength)} {selected.maxLength === 1 ? 'character' : 'characters'}. {selected.expected && 'Majority type · ' + selected.expected + '.'}</p>
      {stats && <dl>{Object.entries({ Minimum: stats.min, Q1: stats.q1, Median: stats.median,
        Q3: stats.q3, Maximum: stats.max, 'Mean (rounded)': stats.mean }).map(([label, value]) =>
        <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>}
    </div>
    <details className="source">
      <summary>How counts and rules work</summary>
      <p>Distinct values and repeats exclude nulls and include empty strings. Each copy after the first counts as a repeat.</p>
      <p>A type must match more than half the nonempty, non-null values. Other values count as violations.
        Numbers, dates and booleans are checked independently of the saved column type.</p>
      <p>Numeric summaries use valid numbers in majority-numeric columns. With at least four numbers,
        values below Q1 − 1.5 × (Q3 − Q1) or above Q3 + 1.5 × (Q3 − Q1) are outliers. Quartiles use nearest rank.</p>
    </details>
  </>
}
