import { lazy, Suspense, useEffect, useState } from 'react'
import { ApiError, message, request, type Project } from '../api'
import { Explorer } from './Explorer'
import { ImportCSV } from './ImportCSV'
import type { Version } from './csv'
import './datasets.css'

import type { Job } from './Transform'

const Pipelines = lazy(() => import('../pipelines/Pipelines'))

type Props = {
  project: Project; path: string; token: string; canWrite: boolean
  expired: (e: unknown) => void; back: () => void
}

export function Datasets({ project, path, token, canWrite, expired, back }: Props) {
  const [pipeline, setPipeline] = useState<{ job?: Job }>()
  const [versions, setVersions] = useState<Version[]>([])
  const [active, setActive] = useState<Version>()
  const [mode, setMode] = useState<'new' | 'replace' | 'browse'>('browse')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [refresh, setRefresh] = useState(0)
  const [target, setTarget] = useState<{ dataset: string; version: number }>()
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let live = true
    setLoading(true)
    setError('')
    request<Version[]>(path, token).then(items => {
      if (!live) return
      setVersions(items)
      const selected = target && items.find(v => v.dataset === target.dataset && v.version === target.version)
      setActive(selected ?? items[0])
      if (target && !selected) setError('Version unavailable. Refresh the project.')
      if (!items.length && canWrite && !refresh) setMode('new')
    }).catch(e => {
      if (!live) return
      if (e instanceof ApiError && e.status === 401) expired(e)
      else setError(message(e))
    }).finally(() => { if (live) setLoading(false) })
    return () => { live = false }
  }, [path, token, canWrite, refresh])

  // The catalog returns newest versions first within each dataset.
  const latest = new Map<string, Version>()
  for (const v of versions) {
    if (!latest.has(v.dataset)) latest.set(v.dataset, v)
  }
  const history = versions.filter(v => v.dataset === active?.dataset)
  function choose(v: Version) {
    setNotice('')
    setActive(v)
    setMode('browse')
  }
  function saved(v: Version) {
    setVersions([v, ...versions.filter(old => old.dataset !== v.dataset || old.version !== v.version)])
    choose(v)
    setNotice('Saved ' + v.name + ' · Version ' + v.version)
  }
  function openVersion(pin: { dataset: string; version: number }) {
    setNotice('')
    setLoading(true)
    setTarget(pin)
    setRefresh(n => n + 1)
  }

  if (pipeline && active) return <section className="catalog">
    <Suspense fallback={<p role="status">Opening pipelines…</p>}>
      <Pipelines token={token} path={path} project={project.name} versions={versions} initial={active}
        canWrite={canWrite} expired={expired} job={pipeline.job} close={pin => {
          setPipeline(undefined)
          openVersion(pin ?? active)
        }} />
    </Suspense>
  </section>

  return <section className="catalog">
    <button className="link back" onClick={back}>← Projects</button>
    <div className="heading">
      <h1>{project.name}</h1>
      {mode === 'browse' && !loading && !error && <div className="actions">
        {active && <button className="secondary" onClick={() => setPipeline({})}>Pipelines</button>}
        {canWrite && <>
          {active && <button className="secondary" onClick={() => { setMode('replace'); setNotice('') }}>Replace CSV</button>}
          <button onClick={() => { setMode('new'); setNotice('') }}>Import CSV</button>
        </>}
      </div>}
    </div>
    {notice && <p className="success" role="status">{notice}</p>}
    {error && <p role="alert">{error} <button onClick={() => setRefresh(n => n + 1)}>Retry</button></p>}
    {loading && <p role="status">Loading datasets…</p>}
    {!loading && !error && <div className="catalog-body">
      <nav aria-label="Datasets">
        <h2>Datasets <span>{latest.size}</span></h2>
        {!latest.size && <p>No datasets yet</p>}
        {[...latest.values()].map(v => <button key={v.dataset}
          aria-current={v.dataset === active?.dataset && mode === 'browse' ? 'true' : undefined}
          onClick={() => choose(v)}>
          <strong>{v.name}</strong>
          <small>{v.count.toLocaleString()} rows · v{v.version}</small>
        </button>)}
      </nav>
      {mode !== 'browse' ? <ImportCSV token={token} path={path} key={mode}
        replace={mode === 'replace' ? active : undefined} expired={expired} done={saved}
        cancel={() => setMode('browse')} /> :
        active ? <Explorer inspect={job => setPipeline({ job })} key={active.dataset + '/' + active.version} version={active}
          versions={history} catalog={versions} openParent={openVersion} select={choose} open={version => openVersion({ dataset: active.dataset, version })}
          token={token} path={path} expired={expired} canWrite={canWrite} /> :
          <div className="empty"><h2>No datasets yet</h2>
            <p>{canWrite ? 'Import a CSV to explore its rows and columns.' : 'An editor can add the first dataset.'}</p>
          </div>}
    </div>}
  </section>
}
